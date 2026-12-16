/*
 * Copyright 2026 Tofee authors <https://github.com/tofee-iac/tofee/graphs/contributors>
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package workflows

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type PlanState struct {
	activities.GetPlanResult
	CommonTimeout

	UseRecordedEnvironment bool                  `json:"useRecordedEnvironment,omitempty"`
	OperationID            string                `json:"operationId"`
	Replace                []string              `json:"replace,omitempty"`
	RetryPolicy            *temporal.RetryPolicy `json:"retryPolicy,omitempty"`
}

const PlanWorkflowInvalidateSignal = "invalidatePlan"

type PlanInput struct {
	CommonInput

	Destroy             bool                `json:"destroy,omitempty"`
	RefreshOnly         bool                `json:"refreshOnly,omitempty"`
	Replace             []string            `json:"replace,omitempty"`
	Variables           tofu.VariableInputs `json:"variables,omitempty"`
	VariableEnvironment map[string]string   `json:"variableEnvironment"`
}

func (i *PlanInput) Validate() error {
	if i.RefreshOnly && (i.Destroy || len(i.Replace) > 0) {
		return fmt.Errorf("refresh-only cannot be combined with destroy or replace")
	}
	if i.Destroy && len(i.Replace) > 0 {
		return fmt.Errorf("replace cannot be combined with destroy")
	}

	if i.Destroy || i.RefreshOnly {
		return i.ValidateOptions()
	}

	if slices.Contains(i.Replace, "") {
		return fmt.Errorf("replacement address must not be empty")
	}

	return i.CommonInput.Validate()
}

type PlanResult struct {
	Details    json.RawMessage `json:"details,omitempty"`
	Events     tofu.UIEvents   `json:"events"`
	WorkflowID string          `json:"workflowId"`
	HasChanges bool            `json:"hasChanges"`
}

type PlanReady struct {
	Details    json.RawMessage `json:"details,omitempty"`
	Events     tofu.UIEvents   `json:"events"`
	WorkflowID string          `json:"workflowId"`
	RevisionID *uuid.UUID      `json:"revisionId"`
	HasChanges bool            `json:"hasChanges"`
}

func PlanWorkflow(ctx workflow.Context, state *PlanState) error {
	logger := workflow.GetLogger(ctx)
	logger.Info("Creating plan", "workspace", state.WorkflowID, "revisionId", state.RevisionID)

	retryPolicy := state.RetryPolicy
	if retryPolicy == nil {
		retryPolicy = &temporal.RetryPolicy{}
	}

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: state.GetTimeout(),
		RetryPolicy:         retryPolicy,
		HeartbeatTimeout:    time.Minute,
		WaitForCancellation: true,
	})

	if err := workflow.SetQueryHandler(ctx, PlanWorkflowGetPlanQuery, func() (*PlanState, error) {
		return state, nil
	}); err != nil {
		return err
	}

	generationCtx, cancelGeneration := workflow.WithCancel(ctx)
	defer cancelGeneration()

	invalidated := false
	invalidationChannel := workflow.GetSignalChannel(ctx, PlanWorkflowInvalidateSignal)
	workflow.Go(ctx, func(ctx workflow.Context) {
		invalidationChannel.Receive(ctx, nil)
		if ctx.Err() != nil {
			return
		}

		logger.Info("Plan invalidated; stopping generation if still running", "wasReady", state.IsReady)
		invalidated = true
		state.IsReady = false
		cancelGeneration()
	})

	err := resolvePlanVariableEnvironment(generationCtx, state)
	if err == nil {
		err = generatePlanWorkflow(generationCtx, state)
	}
	if err != nil && !invalidated {
		logger.Error("Error generating plan", "error", err)
		return err
	}

	if err := workflow.Await(ctx, func() bool { return invalidated }); err != nil {
		return err
	}

	if err := tofee.UpdatePhase(ctx, tofee.PhaseClosed); err != nil {
		return fmt.Errorf("set plan phase to closed: %w", err)
	}

	logger.Info("Plan closed", "workspace", state.WorkflowID, "revisionId", state.RevisionID)
	return nil
}

func resolvePlanVariableEnvironment(ctx workflow.Context, state *PlanState) error {
	if state.UseRecordedEnvironment {
		return nil
	}

	// Existing plan histories did not schedule environment capture.
	if workflow.GetVersion(ctx, "plan-variable-environment", workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return nil
	}

	var environment map[string]string
	if err := workflow.ExecuteActivity(
		ctx,
		a.ResolveVariableEnvironment,
		state.VariableEnvironment,
	).Get(ctx, &environment); err != nil {
		return fmt.Errorf("resolve plan variable environment: %w", err)
	}

	state.VariableEnvironment = environment
	state.UseRecordedEnvironment = true
	return nil
}

func generatePlanWorkflow(ctx workflow.Context, state *PlanState) error {
	logger := workflow.GetLogger(ctx)

	logger.Info("Running clone activity")
	var cloneResult *activities.CloneResult
	cloneInput := activities.CloneInput{FilePath: state.FilePath, Snapshot: state.Snapshot}
	if err := workflow.ExecuteActivity(ctx, a.Clone, cloneInput).Get(ctx, &cloneResult); err != nil {
		return fmt.Errorf("error executing clone activity: %w", err)
	}

	defer pruneCloneDirectory(ctx, cloneResult.Dir)

	state.ExecutionDir = cloneResult.Dir

	logger.Info("Running init activity")
	if err := workflow.ExecuteActivity(
		ctx,
		a.Init,
		activities.InitInput{
			Dir:                 cloneResult.Dir,
			OperationID:         state.OperationID,
			Variables:           state.Variables,
			VariableEnvironment: state.VariableEnvironment,
			WorkflowID:          state.WorkflowID,
		},
	).Get(ctx, nil); err != nil {
		return fmt.Errorf("error executing init activity: %w", err)
	}

	logger.Info("Running snapshot activity")
	var snapshot []byte
	if err := workflow.ExecuteActivity(
		ctx,
		a.Snapshot,
		activities.SnapshotInput{Dir: cloneResult.Dir},
	).Get(ctx, &snapshot); err != nil {
		return fmt.Errorf("error snapshotting plan configuration: %w", err)
	}

	logger.Info("Running plan activity")
	var planResult *activities.PlanResult
	if err := workflow.ExecuteActivity(
		ctx,
		a.Plan,
		activities.PlanInput{
			Destroy:             state.Destroy,
			RefreshOnly:         state.RefreshOnly,
			Dir:                 cloneResult.Dir,
			LockTimeout:         state.LockTimeout,
			OperationID:         state.OperationID,
			Replace:             state.Replace,
			Variables:           state.Variables,
			VariableEnvironment: state.VariableEnvironment,
			WorkflowID:          state.WorkflowID,
		},
	).Get(ctx, &planResult); err != nil {
		return fmt.Errorf("error executing plan activity: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	state.Plan, state.DependencyLock, state.Details = planResult.Plan, planResult.DependencyLock, planResult.Details
	state.IsReady = true
	state.Snapshot = snapshot

	if err := tofee.UpdatePhase(ctx, tofee.PhaseReady); err != nil {
		return fmt.Errorf("set plan phase to ready: %w", err)
	}

	info := workflow.GetInfo(ctx)
	planID := info.WorkflowExecution.ID
	notifyWorkflowID, notifyRunID := state.WorkflowID, ""

	if parent := info.ParentWorkflowExecution; parent != nil {
		notifyWorkflowID = parent.ID
		notifyRunID = parent.RunID
	}

	logger.Info("Plan ready; notifying requester",
		"planId", planID,
		"hasChanges", planResult.HasChanges,
		"notifyWorkflowId", notifyWorkflowID,
	)
	if err := workflow.SignalExternalWorkflow(
		ctx,
		notifyWorkflowID,
		notifyRunID,
		planReadySignalName(planID),
		PlanReady{
			Details:    planResult.Details,
			Events:     planResult.Events,
			WorkflowID: workflow.GetInfo(ctx).WorkflowExecution.ID,
			RevisionID: state.RevisionID,
			HasChanges: planResult.HasChanges,
		},
	).Get(ctx, nil); err != nil {
		return fmt.Errorf("failed to notify workspace that plan is ready: %w", err)
	}

	return nil
}

func planReadySignalName(planID string) string {
	return StackWorkflowPlanReadySignal + ":" + planID
}

// pruneCloneDirectory delete the clone directory, but don't persist any errors
func pruneCloneDirectory(ctx workflow.Context, dir string) {
	logger := workflow.GetLogger(ctx)

	cleanupCtx, cancel := workflow.NewDisconnectedContext(ctx)
	defer cancel()

	logger.Debug("Pruning clone directory", "dir", dir)
	if err := workflow.ExecuteActivity(cleanupCtx, a.Prune, dir).Get(cleanupCtx, nil); err != nil {
		logger.Warn("Failed to prune clone directory", "dir", dir, "error", err)
	}
}
