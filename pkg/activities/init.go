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

package activities

import (
	"context"
	"strings"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/activity"
)

type InitInput struct {
	VariableEnvironment map[string]string   `json:"variableEnvironment"`
	Dir                 string              `json:"directory"`
	OperationID         string              `json:"operationId"`
	Variables           tofu.VariableInputs `json:"variables,omitempty"`
	WorkflowID          string              `json:"workflowId"`
}

func (a *Activities) Init(ctx context.Context, input *InitInput) error {
	a = a.withVariableEnvironment(input.VariableEnvironment)

	logger := activity.GetLogger(ctx)
	logger.Debug("Initialising workspace", "directory", input.Dir, "workspaceId", input.WorkflowID, "operationId", input.OperationID)

	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	workspaceName, err := tofee.GetWorkspaceNameFromWorkflowID(input.WorkflowID)
	if err != nil {
		return err
	}

	output := newCommandOutput(ctx, input.WorkflowID, input.OperationID, tofu.OperationInit)
	defer output.Flush()

	events, err := a.tf.Init(
		ctx,
		workspaceName,
		input.Dir,
		input.Variables,
		output.Stdout,
		output.Stderr,
	)
	if err != nil {
		logger.Error("Error initialising workspace", "error", err)

		message := output.stderrText.String()
		if strings.TrimSpace(message) == "" {
			message = output.stdoutText.String()
		}

		return tofee.NewOperationFailureError(
			tofu.OperationInit,
			tofee.TypeInitFailed,
			events,
			message,
			err,
		)
	}

	logger.Debug("OpenTofu initialisation completed")
	return nil
}
