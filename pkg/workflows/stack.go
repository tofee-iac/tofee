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

	"go.temporal.io/sdk/workflow"
)

type stackState struct {
	DeleteRequested bool
}

func stackWorkflowDeleteUpdateHandler(_ workflow.Context, state *stackState) error {
	state.DeleteRequested = true
	return nil
}

func StackWorkflow(ctx workflow.Context) error {
	info := workflow.GetInfo(ctx)

	logger := workflow.GetLogger(ctx)
	logger.Info("Creating new workspace", "id", info.WorkflowExecution.ID, "runId", info.WorkflowExecution.RunID)

	state := &stackState{}

	// Register listeners to plan/apply/delete changes

	logger.Debug("Registering delete listener")
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowDeleteUpdate,
		func(ctx workflow.Context) error {
			return stackWorkflowDeleteUpdateHandler(ctx, state)
		},
		workflow.UpdateHandlerOptions{},
	); err != nil {
		return fmt.Errorf("error registering delete handler: %w", err)
	}

	if err := workflow.Await(ctx, func() bool {
		return state.DeleteRequested && workflow.AllHandlersFinished(ctx)
	}); err != nil {
		return fmt.Errorf("error waiting for workflow to complete: %w", err)
	}

	// Delete the workspace - this leaves resources running unless an explicit "delete" update received
	logger.Info("Deleting workspace", "id", info.WorkflowExecution.ID, "runId", info.WorkflowExecution.RunID)

	return nil
}
