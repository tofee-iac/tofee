/*
 * Copyright 2026 Toforal authors <https://github.com/toforal/toforal/graphs/contributors>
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

	"github.com/toforal/toforal/pkg/activities"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type stackState struct {
	ApplyInProgress        bool   `json:"applyInProgress"`
	DeleteRequested        bool   `json:"deleteRequested"`
	ContinueAsNewRequested bool   `json:"continueAsNewRequested,omitempty"`
	State                  []byte `json:"tfState"`
}

type ApplyInput struct {
	FilePath string `json:"filePath"`
}

type ApplyResult struct{}

func StackStartWorkflowOptions(workspaceName string) client.StartWorkflowOptions {
	return client.StartWorkflowOptions{
		ID:                       workspaceName,
		TaskQueue:                TaskQueue,
		WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING,
	}
}

func StackWorkflow(ctx workflow.Context, state *stackState) error {
	info := workflow.GetInfo(ctx)

	workspaceName := info.WorkflowExecution.ID
	runID := info.WorkflowExecution.RunID

	if state == nil {
		state = &stackState{}
	}

	logger := workflow.GetLogger(ctx)
	logger.Info("Creating new workspace", "workspace", workspaceName, "runId", runID)

	// Register listeners to plan/apply/delete changes
	if err := registerStackWorkflowListeners(ctx, state); err != nil {
		return err
	}

	logger.Info("Workspace running and awaiting commands", "workspace", workspaceName)
	if err := workflow.Await(ctx, func() bool {
		return (state.ContinueAsNewRequested || state.DeleteRequested) &&
			workflow.AllHandlersFinished(ctx)
	}); err != nil {
		return fmt.Errorf("error waiting for workflow to complete: %w", err)
	}

	if state.DeleteRequested {
		// Delete the workspace - this leaves resources running unless an explicit "delete" update received
		logger.Info("Deleting workspace", "workspace", workspaceName, "runId", runID)
		return nil
	}

	logger.Info("Continuing as new", "workspace", workspaceName, "runId", runID)
	state.ContinueAsNewRequested = false
	return workflow.NewContinueAsNewError(ctx, StackWorkflow, state)
}

func checkChangeCanBeMade(ctx workflow.Context, state *stackState) error {
	logger := workflow.GetLogger(ctx)

	logger.Debug("Checking if delete has been requested", "isDeleting", state.DeleteRequested)
	if state.DeleteRequested {
		return ErrDeleteInProgress
	}

	logger.Debug("Checking if apply in progress", "isApplying", state.ApplyInProgress)
	if state.ApplyInProgress {
		return ErrApplyInProgress
	}

	return nil
}

func registerStackWorkflowListeners(ctx workflow.Context, state *stackState) error {
	if err := registerStackWorkflowOperationListeners(ctx, state); err != nil {
		return err
	}

	if err := registerStackWorkflowStateListeners(ctx, state); err != nil {
		return err
	}

	return nil
}

func registerStackWorkflowOperationListeners(ctx workflow.Context, state *stackState) error {
	info := workflow.GetInfo(ctx)
	logger := workflow.GetLogger(ctx)

	workspaceName := info.WorkflowExecution.ID
	runID := info.WorkflowExecution.RunID

	logger.Debug("Registering plan listener", "workspace", workspaceName, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowPlanUpdate,
		func(ctx workflow.Context) error {
			return stackWorkflowPlanUpdateHandler(ctx, state)
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context) error {
				if err := checkChangeCanBeMade(ctx, state); err != nil {
					return err
				}
				return nil
			},
		},
	); err != nil {
		return fmt.Errorf("error registering plan handler: %w", err)
	}

	logger.Debug("Registering apply listener", "workspace", workspaceName, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowApplyUpdate,
		func(ctx workflow.Context, input *ApplyInput) (*ApplyResult, error) {
			return stackWorkflowApplyUpdateHandler(ctx, state, input)
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context, input *ApplyInput) error {
				if input == nil {
					return fmt.Errorf("requires ApplyInput data")
				}

				if input.FilePath == "" {
					return fmt.Errorf("file path is required")
				}

				if err := checkChangeCanBeMade(ctx, state); err != nil {
					return err
				}
				return nil
			},
		},
	); err != nil {
		return fmt.Errorf("error registering apply handler: %w", err)
	}

	logger.Debug("Registering delete listener", "workspace", workspaceName, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowDeleteUpdate,
		func(ctx workflow.Context) error {
			return stackWorkflowDeleteUpdateHandler(ctx, state)
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context) error {
				if err := checkChangeCanBeMade(ctx, state); err != nil {
					return err
				}
				return nil
			},
		},
	); err != nil {
		return fmt.Errorf("error registering delete handler: %w", err)
	}

	return nil
}

func registerStackWorkflowStateListeners(ctx workflow.Context, state *stackState) error {
	info := workflow.GetInfo(ctx)
	logger := workflow.GetLogger(ctx)

	workspaceName := info.WorkflowExecution.ID
	runID := info.WorkflowExecution.RunID

	logger.Debug("Registering delete state listener", "workspace", workspaceName, "runId", runID)
	if err := workflow.SetUpdateHandler(
		ctx,
		StackWorkflowDeleteStateUpdate,
		func(_ workflow.Context) error {
			logger.Info("Deleting TF State")
			state.State = []byte("")
			return nil
		},
	); err != nil {
		return fmt.Errorf("error registering delete state handler: %w", err)
	}

	logger.Debug("Registering read state listener", "workspace", workspaceName, "runId", runID)
	if err := workflow.SetQueryHandler(
		ctx,
		StackWorkflowReadStateQuery,
		func() ([]byte, error) {
			return state.State, nil
		},
	); err != nil {
		return fmt.Errorf("error registering read state handler: %w", err)
	}

	logger.Debug("Registering write state listener", "workspace", workspaceName, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowWriteStateUpdate,
		func(ctx workflow.Context, newState []byte) ([]byte, error) {
			logger.Info("Updating TF State")
			state.State = newState
			return newState, nil
		},
		workflow.UpdateHandlerOptions{},
	); err != nil {
		return fmt.Errorf("error registering write state handler: %w", err)
	}

	return nil
}

func stackWorkflowApplyUpdateHandler(ctx workflow.Context, state *stackState, input *ApplyInput) (*ApplyResult, error) {
	logger := workflow.GetLogger(ctx)

	workspaceName := workflow.GetInfo(ctx).WorkflowExecution.ID

	if err := checkChangeCanBeMade(ctx, state); err != nil {
		return nil, err
	}

	logger.Debug("Starting apply", "status", state.ApplyInProgress)
	state.ApplyInProgress = true
	defer func() {
		logger.Debug("Ending apply", "status", state.ApplyInProgress)
		state.ApplyInProgress = false
	}()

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
		activities.CloneInput{FilePath: input.FilePath},
	).Get(ctx, &cloneResult); err != nil {
		logger.Error("Error executing clone activity", "error", err)
		return nil, err
	}

	logger.Info("Running init activity")
	if err := workflow.ExecuteActivity(
		ctx,
		a.Init,
		activities.InitInput{Dir: cloneResult.Dir},
	).Get(ctx, nil); err != nil {
		logger.Error("Error executing init activity", "error", err)
		return nil, err
	}

	logger.Info("Running apply activity")
	applyCtx := withActivityOptions(ctx, func(ao *workflow.ActivityOptions) {
		ao.StartToCloseTimeout = 30 * time.Minute
	})
	var applyResult *activities.ApplyResult
	if err := workflow.ExecuteActivity(
		applyCtx,
		a.Apply,
		activities.ApplyInput{
			Dir:           cloneResult.Dir,
			WorkspaceName: workspaceName,
		},
	).Get(applyCtx, applyResult); err != nil {
		logger.Error("Error executing apply activity", "error", err)
		return nil, err
	}

	state.ContinueAsNewRequested = true

	return nil, nil
}

func stackWorkflowDeleteUpdateHandler(_ workflow.Context, state *stackState) error {
	state.DeleteRequested = true
	return nil
}

func stackWorkflowPlanUpdateHandler(ctx workflow.Context, state *stackState) error {
	return nil
}

func withActivityOptions(
	ctx workflow.Context,
	configure func(*workflow.ActivityOptions),
) workflow.Context {
	opts := workflow.GetActivityOptions(ctx)
	configure(&opts)
	return workflow.WithActivityOptions(ctx, opts)
}
