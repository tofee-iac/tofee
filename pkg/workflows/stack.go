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

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"
)

type stackState struct {
	DeleteRequested bool
}

func StackStartWorkflowOptions(workspaceName string) client.StartWorkflowOptions {
	return client.StartWorkflowOptions{
		ID:                       workspaceName,
		TaskQueue:                TaskQueue,
		WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING,
	}
}

func StackWorkflow(ctx workflow.Context) error {
	info := workflow.GetInfo(ctx)

	logger := workflow.GetLogger(ctx)
	logger.Info("Creating new workspace", "id", info.WorkflowExecution.ID, "runId", info.WorkflowExecution.RunID)

	state := &stackState{}

	// Register listeners to plan/apply/delete changes
	logger.Debug("Registering plan listener", "workspace", info.WorkflowExecution.ID, "runId", info.WorkflowExecution.RunID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowPlanUpdate,
		func(ctx workflow.Context) error {
			return stackWorkflowPlanUpdateHandler(ctx, state)
		},
		workflow.UpdateHandlerOptions{},
	); err != nil {
		return fmt.Errorf("error registering apply handler: %w", err)
	}

	logger.Debug("Registering apply listener", "workspace", info.WorkflowExecution.ID, "runId", info.WorkflowExecution.RunID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowApplyUpdate,
		func(ctx workflow.Context) error {
			return stackWorkflowApplyUpdateHandler(ctx, state)
		},
		workflow.UpdateHandlerOptions{},
	); err != nil {
		return fmt.Errorf("error registering apply handler: %w", err)
	}

	logger.Debug("Registering delete listener", "workspace", info.WorkflowExecution.ID, "runId", info.WorkflowExecution.RunID)
	if err := workflow.SetUpdateHandler(
		ctx,
		StackWorkflowDeleteUpdate,
		func(ctx workflow.Context) error {
			return stackWorkflowDeleteUpdateHandler(ctx, state)
		},
	); err != nil {
		return fmt.Errorf("error registering delete handler: %w", err)
	}

	logger.Info("Workspace running and awaiting commands", "workspace", info.WorkflowExecution.ID)
	if err := workflow.Await(ctx, func() bool {
		return state.DeleteRequested && workflow.AllHandlersFinished(ctx)
	}); err != nil {
		return fmt.Errorf("error waiting for workflow to complete: %w", err)
	}

	// Delete the workspace - this leaves resources running unless an explicit "delete" update received
	logger.Info("Deleting workspace", "workspace", info.WorkflowExecution.ID, "runId", info.WorkflowExecution.RunID)

	return nil
}

func stackWorkflowApplyUpdateHandler(ctx workflow.Context, state *stackState) error {
	return nil
}

func stackWorkflowDeleteUpdateHandler(_ workflow.Context, state *stackState) error {
	state.DeleteRequested = true
	return nil
}

func stackWorkflowPlanUpdateHandler(ctx workflow.Context, state *stackState) error {
	return nil
}
