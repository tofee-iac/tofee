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

	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/activity"
)

type PlanInput struct {
	Destroy     bool   `json:"destroy,omitempty"`
	Dir         string `json:"directory"`
	OperationID string `json:"operationId"`
	WorkflowID  string `json:"workflowId"`
}

type PlanResult struct {
	DependencyLock []byte `json:"dependencyLock"`
	Events         tofu.UIEvents
	Plan           []byte `json:"plan"`
}

func (a *Activities) Plan(ctx context.Context, input *PlanInput) (*PlanResult, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Planning workspace")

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

	logger.Debug("Creating temporary directory")
	outDir, err := os.MkdirTemp("", "plan-*")
	if err != nil {
		logger.Error("Error creating temporary directory", "error", err)
		return nil, err
	}

	result, err := a.tf.Plan(
		ctx,
		workspaceName,
		input.Dir,
		outDir,
		input.Destroy,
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
		filepath.Join(input.Dir, ".terraform.lock.hcl"),
	)
	if err != nil {
		return nil, fmt.Errorf("error reading plan dependency lock file: %w", err)
	}

	return &PlanResult{
		DependencyLock: dependencyLock,
		Events:         result.Events,
		Plan:           result.Plan,
	}, nil
}
