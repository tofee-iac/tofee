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
	"uuid"

	"go.temporal.io/sdk/workflow"
)

type planState struct {
	WorkspaceName string     `json:"workspaceName"`
	RevisionID    *uuid.UUID `json:"revisionId"`
	Plan          []byte     `json:"plan,omitempty"`
}

const PlanWorkflowInvalidateSignal = "invalidatePlan"

type PlanResult struct {
	WorkflowID string `json:"workflowId"`
}

func PlanWorkflow(ctx workflow.Context, state *planState) error {
	logger := workflow.GetLogger(ctx)
	logger.Info("Creating plan", "workspace", state.WorkspaceName, "revisionId", state.RevisionID)

	// @todo(sje): prepare configuration and generate a saved plan.

	invalidated := workflow.GetSignalChannel(ctx, PlanWorkflowInvalidateSignal)
	invalidated.Receive(ctx, nil)

	if err := ctx.Err(); err != nil {
		return err
	}

	logger.Info("Plan invalidated", "workspace", state.WorkspaceName, "revisionId", state.RevisionID)

	return nil
}
