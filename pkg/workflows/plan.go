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
	"fmt"
	"time"
	"uuid"

	"github.com/tofee-iac/tofee/pkg/activities"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type planState struct {
	FilePath      string     `json:"filePath"`
	WorkspaceName string     `json:"workspaceName"`
	RevisionID    *uuid.UUID `json:"revisionId"`
	Plan          []byte     `json:"plan,omitempty"`
}

const PlanWorkflowInvalidateSignal = "invalidatePlan"

type PlanInput struct {
	FilePath string `json:"filePath"`
}

type PlanResult struct {
	WorkflowID string `json:"workflowId"`
}

func PlanWorkflow(ctx workflow.Context, state *planState) error {
	logger := workflow.GetLogger(ctx)
	logger.Info("Creating plan", "workspace", state.WorkspaceName, "revisionId", state.RevisionID)

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    time.Minute,
			MaximumAttempts:    5,
		},
		HeartbeatTimeout: time.Minute,
	})

	logger.Info("Running clone activity")
	var cloneResult *activities.CloneResult
	if err := workflow.ExecuteActivity(
		ctx,
		a.Clone,
		activities.CloneInput{FilePath: state.FilePath},
	).Get(ctx, &cloneResult); err != nil {
		logger.Error("Error executing clone activity", "error", err)
		return err
	}

	logger.Info("Running init activity")
	if err := workflow.ExecuteActivity(
		ctx,
		a.Init,
		activities.InitInput{
			Dir:           cloneResult.Dir,
			WorkspaceName: state.WorkspaceName,
		},
	).Get(ctx, nil); err != nil {
		logger.Error("Error executing init activity", "error", err)
		return err
	}

	logger.Info("Running apply activity")
	planCtx := withActivityOptions(ctx, func(ao *workflow.ActivityOptions) {
		ao.StartToCloseTimeout = 30 * time.Minute
	})
	var planResult *activities.PlanResult
	if err := workflow.ExecuteActivity(
		planCtx,
		a.Plan,
		activities.PlanInput{
			Dir:           cloneResult.Dir,
			WorkspaceName: state.WorkspaceName,
		},
	).Get(planCtx, &planResult); err != nil {
		logger.Error("Error executing plan activity", "error", err)
		return err
	}
	state.Plan = planResult.Plan

	logger.Info("Notifying plan readiness")
	if err := workflow.SignalExternalWorkflow(
		ctx,
		state.WorkspaceName,
		"",
		StackWorkflowPlanReadySignal,
		PlanReady{
			WorkflowID: workflow.GetInfo(ctx).WorkflowExecution.ID,
			RevisionID: state.RevisionID,
		},
	).Get(ctx, nil); err != nil {
		return fmt.Errorf("failed to notify workspace that plan is ready: %w", err)
	}

	invalidated := workflow.GetSignalChannel(ctx, PlanWorkflowInvalidateSignal)
	invalidated.Receive(ctx, nil)

	if err := ctx.Err(); err != nil {
		return err
	}

	logger.Info("Plan invalidated", "workspace", state.WorkspaceName, "revisionId", state.RevisionID)

	return nil
}

type PlanReady struct {
	WorkflowID string     `json:"workflowId"`
	RevisionID *uuid.UUID `json:"revisionId"`
}
