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
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/activity"
)

type ApplyInput struct {
	VariableEnvironment map[string]string               `json:"variableEnvironment"`
	Destroy             bool                            `json:"destroy,omitempty"`
	Dir                 string                          `json:"directory"`
	Import              *tofu.ImportInput               `json:"import,omitempty"`
	LockTimeout         time.Duration                   `json:"lockTimeout,omitempty"`
	Move                *tofu.StateMoveInput            `json:"move,omitempty"`
	OperationID         string                          `json:"operationId"`
	PlanFile            string                          `json:"planFile"`
	Plan                []byte                          `json:"plan,omitempty"`
	Push                *tofu.StatePushInput            `json:"push,omitempty"`
	RemoveAddresses     []string                        `json:"removeAddresses,omitempty"`
	ReplaceProvider     *tofu.StateReplaceProviderInput `json:"replaceProvider,omitempty"`
	Untaint             *tofu.UntaintInput              `json:"untaint,omitempty"`
	Variables           tofu.VariableInputs             `json:"variables,omitempty"`
	WorkflowID          string                          `json:"workflowId"`
}

func (a *Activities) Apply(ctx context.Context, input *ApplyInput) (tofu.UIEvents, error) {
	a = a.withVariableEnvironment(input.VariableEnvironment)

	logger := activity.GetLogger(ctx)
	logger.Info(
		"Applying workspace",
		"workspaceId", input.WorkflowID,
		"operationId", input.OperationID,
		"savedPlan", len(input.Plan) > 0,
		"destroy", input.Destroy,
		"import", input.Import != nil,
		"removeAddressCount", len(input.RemoveAddresses),
		"move", input.Move != nil,
		"push", input.Push != nil,
		"replaceProvider", input.ReplaceProvider != nil,
		"untaint", input.Untaint != nil,
	)

	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	workspaceName, err := tofee.GetWorkspaceNameFromWorkflowID(input.WorkflowID)
	if err != nil {
		return nil, err
	}

	operation := tofu.OperationApply
	errorType := tofee.TypeApplyFailed

	if input.Destroy {
		operation = tofu.OperationDestroy
	}
	if input.Import != nil {
		operation = tofu.OperationImport
		errorType = tofee.TypeImportFailed
	}
	if input.RemoveAddresses != nil {
		operation = tofu.OperationStateRemove
		errorType = tofee.TypeStateRemoveFailed
	}
	if input.Move != nil {
		operation = tofu.OperationStateMove
		errorType = tofee.TypeStateMoveFailed
	}
	if input.Push != nil {
		operation = tofu.OperationStatePush
		errorType = tofee.TypeStatePushFailed
	}

	if input.ReplaceProvider != nil {
		operation = tofu.OperationStateReplaceProvider
		errorType = tofee.TypeStateReplaceProviderFailed
	}

	if input.Untaint != nil {
		operation = tofu.OperationUntaint
		errorType = tofee.TypeUntaintFailed
	}

	output := newCommandOutput(ctx, input.WorkflowID, input.OperationID, operation)
	defer output.Flush()

	if err := a.unlock(ctx, input.WorkflowID, input.Dir, output); err != nil {
		return nil, err
	}

	var planFile string
	if len(input.Plan) > 0 {
		planFile = filepath.Join(input.Dir, tofu.AppliedPlanFile)

		if err := os.WriteFile(planFile, input.Plan, 0o600); err != nil {
			return nil, fmt.Errorf("error writing saved plan: %w", err)
		}
	}

	events, err := a.executeApply(ctx, input, workspaceName, planFile, output)
	if err != nil {
		logger.Error("Error applying workspace", "error", err)

		return nil, tofee.NewOperationFailureError(
			operation,
			errorType,
			events,
			output.stderrText.String(),
			err,
		)
	}

	logger.Info(
		"OpenTofu operation completed",
		"operation", operation,
		"eventCount", len(events),
	)
	return events, nil
}

func (a *Activities) executeApply(
	ctx context.Context,
	input *ApplyInput,
	workspaceName, planFile string,
	output *commandOutput,
) (tofu.UIEvents, error) {
	if input.Untaint != nil {
		return a.tf.Untaint(
			ctx,
			workspaceName,
			input.Dir,
			input.Untaint,
			input.LockTimeout,
			output.Stdout,
			output.Stderr,
		)
	}

	if input.Import != nil {
		return a.tf.Import(
			ctx,
			workspaceName,
			input.Dir,
			input.Import,
			input.LockTimeout,
			output.Stdout,
			output.Stderr,
		)
	}

	if input.Push != nil {
		return a.tf.StatePush(
			ctx,
			workspaceName,
			input.Dir,
			input.Push,
			input.LockTimeout,
			output.Stdout,
			output.Stderr,
		)
	}

	if input.RemoveAddresses != nil {
		return a.tf.StateRemove(
			ctx,
			workspaceName,
			input.Dir,
			input.RemoveAddresses,
			input.LockTimeout,
			output.Stdout,
			output.Stderr,
		)
	}

	if input.Move != nil {
		return a.tf.StateMove(
			ctx,
			workspaceName,
			input.Dir,
			input.Move,
			input.LockTimeout,
			output.Stdout,
			output.Stderr,
		)
	}

	if input.ReplaceProvider != nil {
		return a.tf.StateReplaceProvider(
			ctx,
			workspaceName,
			input.Dir,
			input.ReplaceProvider,
			input.LockTimeout,
			output.Stdout,
			output.Stderr,
		)
	}

	return a.tf.Apply(
		ctx,
		workspaceName,
		input.Dir,
		planFile,
		input.Destroy,
		input.Variables,
		input.LockTimeout,
		output.Stdout,
		output.Stderr,
	)
}
