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

	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
)

const ApplyStackPlanUpdate = "applyUpdate"

type ApplyStackPlanInput struct {
	WorkflowID string          `json:"workflowId"`
	RunID      string          `json:"runId"`
	PlanID     string          `json:"planId"`
	Request    json.RawMessage `json:"request"`
}

func (a *Activities) ApplyStackPlan(ctx context.Context, input *ApplyStackPlanInput) error {
	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	if input.RunID == "" || input.PlanID == "" {
		return temporal.NewNonRetryableApplicationError(
			"Stack run ID and plan ID are required",
			tofee.TypeInvalidPlan,
			nil,
		)
	}

	c := activity.GetClient(ctx)
	updateID := "apply:" + input.PlanID
	logger := activity.GetLogger(ctx)
	logger.Info(
		"Waiting for stack apply result",
		"workspaceId", input.WorkflowID,
		"stackRunId", input.RunID,
		"planId", input.PlanID,
		"updateId", updateID,
	)

	handle := c.GetWorkflowUpdateHandle(client.GetWorkflowUpdateHandleOptions{
		WorkflowID: input.WorkflowID,
		RunID:      input.RunID,
		UpdateID:   updateID,
	})

	err := handle.Get(ctx, nil)
	if _, missing := errors.AsType[*serviceerror.NotFound](err); missing {
		logger.Info("No existing apply Update found; submitting saved drift plan", "planId", input.PlanID)
		handle, err = c.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
			WorkflowID:   input.WorkflowID,
			RunID:        input.RunID,
			UpdateID:     updateID,
			UpdateName:   ApplyStackPlanUpdate,
			WaitForStage: client.WorkflowUpdateStageAccepted,
			Args:         []any{input.Request},
		})
		if err == nil {
			err = handle.Get(ctx, nil)
		}
	}

	if _, failed := errors.AsType[*temporal.ApplicationError](err); failed {
		return temporal.NewNonRetryableApplicationError(
			"Stack apply failed",
			tofee.TypeApplyFailed,
			err,
		)
	}

	if _, missing := errors.AsType[*serviceerror.NotFound](err); missing {
		return temporal.NewNonRetryableApplicationError(
			"Stack run or saved plan is no longer available",
			tofee.TypeWorkspaceUnavailable,
			err,
		)
	}

	if err == nil {
		logger.Info("Stack apply result received", "planId", input.PlanID)
	}
	return err
}
