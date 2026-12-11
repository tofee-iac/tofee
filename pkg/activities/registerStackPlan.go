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
	"errors"
	"uuid"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
)

const RegisterStackPlanUpdate = "registerPlan"

func (a *Activities) RegisterStackPlan(ctx context.Context, workflowID, planID string, revisionID *uuid.UUID) error {
	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	c := activity.GetClient(ctx)

	handle, err := c.UpdateWorkflow(
		ctx,
		client.UpdateWorkflowOptions{
			WorkflowID:   workflowID,
			UpdateID:     "register:" + planID,
			UpdateName:   RegisterStackPlanUpdate,
			WaitForStage: client.WorkflowUpdateStageCompleted,
			Args:         []any{planID, revisionID},
		},
	)
	if err == nil {
		err = handle.Get(ctx, nil)
	}

	if _, missing := errors.AsType[*serviceerror.NotFound](err); missing {
		return temporal.NewNonRetryableApplicationError(
			"Workspace no longer exists",
			tofee.TypeWorkspaceUnavailable,
			err,
		)
	}

	if appErr, ok := errors.AsType[*temporal.ApplicationError](err); ok &&
		appErr.NonRetryable() {
		return appErr
	}

	return err
}
