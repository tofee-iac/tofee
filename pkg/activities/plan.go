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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/activity"
)

type PlanInput struct {
	VariableEnvironment map[string]string   `json:"variableEnvironment"`
	Destroy             bool                `json:"destroy,omitempty"`
	Dir                 string              `json:"directory"`
	LockTimeout         time.Duration       `json:"lockTimeout,omitempty"`
	OperationID         string              `json:"operationId"`
	RefreshOnly         bool                `json:"refreshOnly,omitempty"`
	Replace             []string            `json:"replace,omitempty"`
	Variables           tofu.VariableInputs `json:"variables,omitempty"`
	WorkflowID          string              `json:"workflowId"`
}

type PlanResult struct {
	Details        json.RawMessage `json:"details,omitempty"`
	DependencyLock []byte          `json:"dependencyLock"`
	Events         tofu.UIEvents   `json:"events"`
	Plan           []byte          `json:"plan"`
	HasChanges     bool            `json:"hasChanges"`
}

func (a *Activities) Plan(ctx context.Context, input *PlanInput) (*PlanResult, error) {
	a = a.withVariableEnvironment(input.VariableEnvironment)

	logger := activity.GetLogger(ctx)
	logger.Info("Planning workspace",
		"workspaceId", input.WorkflowID,
		"operationId", input.OperationID,
		"destroy", input.Destroy,
		"refreshOnly", input.RefreshOnly,
		"replaceCount", len(input.Replace),
		"variableInputCount", len(input.Variables),
		"environmentVariableCount", len(input.VariableEnvironment),
	)

	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	workspaceName, err := tofee.GetWorkspaceNameFromWorkflowID(input.WorkflowID)
	if err != nil {
		return nil, err
	}

	output := newCommandOutput(ctx, input.WorkflowID, input.OperationID, tofu.OperationPlan)
	defer output.Flush()

	if err := a.unlock(ctx, input.WorkflowID, input.Dir, output); err != nil {
		return nil, err
	}

	result, err := a.tf.Plan(
		ctx,
		workspaceName,
		input.Dir,
		input.Dir,
		input.Destroy,
		input.RefreshOnly,
		input.Replace,
		input.Variables,
		input.LockTimeout,
		output.Stdout,
		output.Stderr,
	)
	if err != nil {
		logger.Error("Error planning workspace", "error", err)

		var events tofu.UIEvents
		if result != nil {
			events = result.Events
		}

		return nil, tofee.NewOperationFailureError(
			tofu.OperationPlan,
			tofee.TypePlanFailed,
			events,
			output.stderrText.String(),
			err,
		)
	}

	dependencyLock, err := os.ReadFile(
		filepath.Join(input.Dir, tofu.DependencyLockFile),
	)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("error reading plan dependency lock file: %w", err)
	}

	logger.Info("OpenTofu plan completed", "hasChanges", result.HasChanges, "eventCount", len(result.Events))
	return &PlanResult{
		DependencyLock: dependencyLock,
		Details:        result.Details,
		Events:         result.Events,
		Plan:           result.Plan,
		HasChanges:     result.HasChanges,
	}, nil
}
