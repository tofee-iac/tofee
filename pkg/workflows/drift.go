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
	"time"

	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/utils"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type DriftMode string

const (
	DriftModeApply  DriftMode = "apply"
	DriftModeNotify DriftMode = "notify"
)

var driftModes = map[DriftMode]struct{}{
	DriftModeApply:  {},
	DriftModeNotify: {},
}

func ParseDriftMode(t string) (DriftMode, error) {
	normalised := DriftMode(t)

	if _, ok := driftModes[normalised]; ok {
		return normalised, nil
	}

	return "", fmt.Errorf(
		"invalid drift mode %q (must be %q or %q)",
		t,
		DriftModeApply,
		DriftModeNotify,
	)
}

type DriftInput struct {
	CommonTimeout
	CommonRetryPolicy

	WorkspaceName string   `json:"workspace"`
	Mode          string   `json:"mode"`
	NotifyTargets []string `json:"notifyTargets"`
	PolicyID      string   `json:"policyId,omitempty"`
}

func (d *DriftInput) Validate() error {
	if err := d.CommonTimeout.Validate(); err != nil {
		return err
	}
	if err := d.CommonRetryPolicy.Validate(); err != nil {
		return err
	}

	if d.WorkspaceName == "" {
		return fmt.Errorf("workspace name is required")
	}

	mode, err := ParseDriftMode(d.Mode)
	if err != nil {
		return err
	}

	if mode == DriftModeNotify {
		if len(d.NotifyTargets) == 0 {
			return fmt.Errorf("notify targets require in notify mode")
		}
		for k, t := range d.NotifyTargets {
			if t == "" {
				return fmt.Errorf("empty notify target found as position %d", k)
			}
		}
	}

	return nil
}

func DriftWorkflow(ctx workflow.Context, input *DriftInput) (*tofee.DriftData, error) {
	// Validate
	if input == nil {
		return nil, fmt.Errorf("drift input not provided")
	}

	if err := input.Validate(); err != nil {
		return nil, fmt.Errorf("drift input data invalid: %w", err)
	}

	// Get the latest snapshot from the workspace
	// info := workflow.GetInfo(ctx)
	logger := workflow.GetLogger(ctx)
	workspaceID := GetWorkflowIDFromWorkspaceName(input.WorkspaceName)

	activityCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: input.GetTimeout(),
		HeartbeatTimeout:    input.GetHeartbeatTimeout(),
		RetryPolicy:         input.RetryPolicy(),
		WaitForCancellation: true,
	})

	logger.Info("Drift check started", "workspace", input.WorkspaceName, "mode", input.Mode, "policyId", input.PolicyID)
	var snapshot *activities.GetStackSnapshotResult
	if err := workflow.ExecuteActivity(activityCtx, a.GetStackSnapshot, workspaceID).Get(activityCtx, &snapshot); err != nil {
		return nil, fmt.Errorf("get drift configuration snapshot: %w", err)
	}

	if err := workflow.UpsertTypedSearchAttributes(
		ctx,
		temporal.NewSearchAttributeKeyKeyword(tofee.SA_REVISION_ID.String()).
			ValueSet(snapshot.RevisionID.String()),
		temporal.NewSearchAttributeKeyKeyword(tofee.SA_PLAN_WORKSPACE.String()).
			ValueSet(input.WorkspaceName),
		temporal.NewSearchAttributeKeyKeyword(tofee.SA_PHASE.String()).
			ValueSet(input.Mode),
	); err != nil {
		return nil, fmt.Errorf("setting drift initial status: %w", err)
	}

	// Run the plan
	child, err := startPlanWorkflow(ctx, &PlanState{
		WorkflowID:             workspaceID,
		RevisionID:             snapshot.RevisionID,
		Snapshot:               snapshot.Snapshot,
		Variables:              snapshot.Variables,
		VariableEnvironment:    snapshot.VariableEnvironment,
		UseRecordedEnvironment: snapshot.VariableEnvironment != nil,
		OperationID:            workflow.GetInfo(ctx).WorkflowExecution.RunID,
		RetryPolicy:            input.RetryPolicy(),
		CommonTimeout:          input.CommonTimeout,
	})
	if err != nil {
		return nil, err
	}

	var execution workflow.Execution
	if err := child.GetChildWorkflowExecution().Get(ctx, &execution); err != nil {
		return nil, fmt.Errorf("error starting drift plan workflow: %w", err)
	}

	logger.Info("Drift plan started", "planId", execution.ID)

	ready, err := waitForPlanReadiness(ctx, child, execution, snapshot)
	if err != nil {
		return nil, err
	}

	logger.Info("Drift detection completed", "planId", ready.WorkflowID,
		"hasChanges", ready.HasChanges, "mode", input.Mode, "revisionId", ready.RevisionID,
	)

	if err := workflow.UpsertTypedSearchAttributes(ctx,
		temporal.NewSearchAttributeKeyBool(tofee.SA_HAS_CHANGES.String()).
			ValueSet(ready.HasChanges),
	); err != nil {
		return nil, fmt.Errorf("setting drift change status: %w", err)
	}

	// Check for drift
	drift := &tofee.DriftData{
		HasChanges:    ready.HasChanges,
		PlanID:        ready.WorkflowID,
		WorkspaceName: input.WorkspaceName,
		WorkspaceID:   workspaceID,
		RevisionID:    ready.RevisionID,
	}
	if err := drift.SetChanges(ready.Events); err != nil {
		return nil, err
	}
	if !ready.HasChanges {
		if err := closeUnchangedDriftPlan(ctx, execution, child); err != nil {
			return nil, err
		}
		return drift, nil
	}

	if err := registerDriftPlan(activityCtx, workspaceID, ready, execution); err != nil {
		return nil, err
	}

	if err := resolveDrift(ctx, input, drift, snapshot.RunID); err != nil {
		return nil, err
	}

	return drift, nil
}

func closeUnchangedDriftPlan(
	ctx workflow.Context,
	execution workflow.Execution,
	child workflow.ChildWorkflowFuture,
) error {
	workflow.GetLogger(ctx).Info("No drift detected; closing unused plan", "planId", execution.ID)
	if err := workflow.SignalExternalWorkflow(
		ctx,
		execution.ID,
		"",
		PlanWorkflowInvalidateSignal,
		nil,
	).Get(ctx, nil); err != nil {
		return fmt.Errorf("invalidate unchanged drift plan: %w", err)
	}

	if err := child.Get(ctx, nil); err != nil {
		return fmt.Errorf("wait for unchanged drift plan to close: %w", err)
	}

	return nil
}

func registerDriftPlan(
	ctx workflow.Context,
	workspaceID string,
	ready *PlanReady,
	execution workflow.Execution,
) error {
	logger := workflow.GetLogger(ctx)

	// Register this plan on the stack workflow - this allows us to invalidate it later
	logger.Info("Registering plan to workspace", "planId", ready.WorkflowID, "workspaceId", workspaceID)
	if err := workflow.ExecuteActivity(
		ctx,
		a.RegisterStackPlan,
		workspaceID,
		ready.WorkflowID,
		ready.RevisionID,
	).Get(ctx, nil); err != nil {
		logger.Warn("Plan registration failed; closing child",
			"planId", ready.WorkflowID,
			"workspaceId", workspaceID,
			"error", err)

		if cleanupErr := workflow.SignalExternalWorkflow(
			ctx,
			execution.ID,
			execution.RunID,
			PlanWorkflowInvalidateSignal,
			nil,
		).Get(ctx, nil); cleanupErr != nil {
			logger.Warn("Error closing unregistered drift plan", "error", cleanupErr)
		}

		return fmt.Errorf("register drift plan with workspace: %w", err)
	}

	return nil
}

func resolveDrift(
	ctx workflow.Context,
	input *DriftInput,
	drift *tofee.DriftData,
	stackRunID string,
) error {
	switch DriftMode(input.Mode) {
	case DriftModeApply:
		return applyDriftPlan(ctx, input, drift.WorkspaceID, stackRunID, drift.PlanID)
	case DriftModeNotify:
		return driftNotify(ctx, drift, input.NotifyTargets)
	default:
		return fmt.Errorf("invalid drift mode: %q", input.Mode)
	}
}

func applyDriftPlan(
	ctx workflow.Context,
	input *DriftInput,
	workspaceID, stackRunID, planID string,
) error {
	if input.PolicyID == "" {
		workflow.GetLogger(ctx).Warn("Automatic remediation skipped: drift policy ID is missing", "planId", planID)
		return fmt.Errorf("automatic drift apply requires a configured policy ID")
	}

	request, err := json.Marshal(ApplyInput{
		CommonTimeout:     input.CommonTimeout,
		CommonRetryPolicy: input.CommonRetryPolicy,
		DriftPolicyID:     input.PolicyID,
		PlanID:            planID,
	})
	if err != nil {
		return fmt.Errorf("encode drift apply request: %w", err)
	}

	applyCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 24 * time.Hour,
		HeartbeatTimeout:    input.GetHeartbeatTimeout(),
		RetryPolicy:         input.RetryPolicy(),
		WaitForCancellation: true,
	})

	workflow.GetLogger(ctx).Info(
		"Submitting automatic drift remediation",
		"planId", planID,
		"policyId", input.PolicyID,
		"workspaceId", workspaceID,
	)
	if err := workflow.ExecuteActivity(
		applyCtx,
		a.ApplyStackPlan,
		activities.ApplyStackPlanInput{
			WorkflowID: workspaceID,
			RunID:      stackRunID,
			PlanID:     planID,
			Request:    request,
		},
	).Get(applyCtx, nil); err != nil {
		workflow.GetLogger(ctx).Error("Automatic drift remediation failed", "planId", planID, "error", err)
		return fmt.Errorf("apply drift plan: %w", err)
	}

	workflow.GetLogger(ctx).Info("Automatic drift remediation completed", "planId", planID)
	return nil
}

func driftNotify(ctx workflow.Context, driftData *tofee.DriftData, targets []string) error {
	logger := workflow.GetLogger(ctx)

	notifyCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    5 * time.Second,
			MaximumAttempts:    5,
		},
	})

	type future struct {
		activity string
		future   workflow.Future
	}

	futures := make([]future, len(targets))

	// Even though they're short, run notification activities in parallel
	for i, item := range targets {
		logger.Info("Starting notification activity", "activity", item, "planId", driftData.PlanID)

		futures[i] = future{
			activity: item,
			future:   workflow.ExecuteActivity(notifyCtx, item, driftData),
		}
	}

	for _, item := range futures {
		if err := item.future.Get(notifyCtx, nil); err != nil {
			logger.Error("Notification activity failed", "activity", item.activity, "error", err)
			return err
		}
		logger.Info("Notification activity completed", "activity", item.activity, "planId", driftData.PlanID)
	}

	return nil
}

func startPlanWorkflow(
	ctx workflow.Context,
	state *PlanState,
) (workflow.ChildWorkflowFuture, error) {
	planID, err := utils.UUID(ctx)
	if err != nil {
		return nil, fmt.Errorf("error creating plan id: %w", err)
	}

	workspaceName, err := GetWorkspaceNameFromWorkflowID(state.WorkflowID)
	if err != nil {
		return nil, err
	}

	mode := PlanModeApply
	if state.Destroy {
		mode = PlanModeDestroy
	} else if state.RefreshOnly {
		mode = PlanModeRefreshOnly
	}

	childCtx := workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{
		WorkflowID:        fmt.Sprintf("plan:%s", planID),
		TaskQueue:         TaskQueue,
		ParentClosePolicy: enums.PARENT_CLOSE_POLICY_ABANDON,
		TypedSearchAttributes: tofee.PlanSearchAttributes(
			mode,
			state.RevisionID.String(),
			workspaceName,
		),
	})

	return workflow.ExecuteChildWorkflow(childCtx, PlanWorkflow, state), nil
}

func waitForPlanReadiness(
	ctx workflow.Context,
	child workflow.ChildWorkflowFuture,
	execution workflow.Execution,
	snapshot *activities.GetStackSnapshotResult,
) (*PlanReady, error) {
	var ready PlanReady
	var waitErr error

	selector := workflow.NewSelector(ctx)

	selector.AddReceive(
		workflow.GetSignalChannel(ctx, planReadySignalName(execution.ID)),
		func(channel workflow.ReceiveChannel, _ bool) {
			channel.Receive(ctx, &ready)
		},
	)

	selector.AddFuture(child, func(future workflow.Future) {
		if err := future.Get(ctx, nil); err != nil {
			waitErr = fmt.Errorf("drift plan failed: %w", err)
			return
		}

		waitErr = fmt.Errorf("drift plan completed before becoming ready")
	})

	selector.AddReceive(ctx.Done(), func(_ workflow.ReceiveChannel, _ bool) {
		waitErr = ctx.Err()
	})

	selector.Select(ctx)

	if waitErr != nil {
		return nil, waitErr
	}

	if ready.WorkflowID != execution.ID || ready.RevisionID == nil {
		return nil, fmt.Errorf("invalid drift plan readiness notification")
	}
	if ready.RevisionID.Compare(*snapshot.RevisionID) != 0 {
		return nil, fmt.Errorf("drift plan revision does not match its snapshot")
	}

	return &ready, nil
}
