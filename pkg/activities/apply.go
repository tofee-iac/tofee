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
	Destroy     bool          `json:"destroy,omitempty"`
	Dir         string        `json:"directory"`
	LockTimeout time.Duration `json:"lockTimeout,omitempty"`
	OperationID string        `json:"operationId"`
	PlanFile    string        `json:"planFile"`
	Plan        []byte        `json:"plan,omitempty"`
	WorkflowID  string        `json:"workflowId"`
}

func (a *Activities) Apply(ctx context.Context, input *ApplyInput) (tofu.UIEvents, error) {
	logger := activity.GetLogger(ctx)
	logger.Info(
		"Applying workspace",
		"workspaceId", input.WorkflowID,
		"operationId", input.OperationID,
		"savedPlan", len(input.Plan) > 0,
		"destroy", input.Destroy,
	)

	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	workspaceName, err := tofee.GetWorkspaceNameFromWorkflowID(input.WorkflowID)
	if err != nil {
		return nil, err
	}

	operation := tofu.OperationApply
	if input.Destroy {
		operation = tofu.OperationDestroy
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

	events, err := a.tf.Apply(
		ctx,
		workspaceName,
		input.Dir,
		planFile,
		input.Destroy,
		input.LockTimeout,
		output.Stdout,
		output.Stderr,
	)
	if err != nil {
		logger.Error("Error applying workspace", "error", err)

		return nil, tofee.NewOperationFailureError(
			operation,
			tofee.TypeApplyFailed,
			events,
			output.stderrText.String(),
			err,
		)
	}

	logger.Info("OpenTofu apply completed", "eventCount", len(events))
	return events, nil
}
