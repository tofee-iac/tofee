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
	"time"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
)

type DriftScheduleInput struct {
	WorkflowID   string          `json:"workflowId"`
	WorkflowName string          `json:"workflowName"`
	TaskQueue    string          `json:"taskQueue"`
	Schedule     string          `json:"schedule,omitempty"`
	Argument     json.RawMessage `json:"argument,omitempty"`
	Jitter       time.Duration   `json:"jitter,omitempty"`
}

func (a *Activities) SetDriftSchedule(ctx context.Context, input *DriftScheduleInput) error {
	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	c := activity.GetClient(ctx)

	workspaceName, err := tofee.GetWorkspaceNameFromWorkflowID(input.WorkflowID)
	if err != nil {
		return err
	}

	schedules := c.ScheduleClient()
	scheduleID := "drift:" + workspaceName
	handle := schedules.GetHandle(ctx, scheduleID)
	logger := activity.GetLogger(ctx)

	if input.Schedule == "" {
		logger.Info("Deleting drift schedule", "scheduleId", scheduleID)
		err := handle.Delete(ctx)
		if _, missing := errors.AsType[*serviceerror.NotFound](err); missing {
			logger.Debug("Drift schedule is already absent", "scheduleId", scheduleID)
			return nil
		}
		return err
	}

	spec := client.ScheduleSpec{
		CronExpressions: []string{input.Schedule},
		Jitter:          input.Jitter,
		TimeZoneName:    "UTC",
	}

	action := &client.ScheduleWorkflowAction{
		ID:        "drift-check:" + workspaceName,
		Workflow:  input.WorkflowName,
		TaskQueue: input.TaskQueue,
		Args: []any{
			input.Argument,
		},
	}

	logger.Info(
		"Creating or updating drift schedule",
		"scheduleId", scheduleID,
		"schedule", input.Schedule,
		"jitter", input.Jitter,
		"overlap", "skip",
	)
	_, err = schedules.Create(ctx, client.ScheduleOptions{
		ID:      scheduleID,
		Spec:    spec,
		Action:  action,
		Overlap: enums.SCHEDULE_OVERLAP_POLICY_SKIP,
	})
	if err == nil {
		logger.Info("Drift schedule created", "scheduleId", scheduleID)
		return nil
	}
	if !errors.Is(err, temporal.ErrScheduleAlreadyRunning) {
		return fmt.Errorf("create drift schedule: %w", err)
	}

	logger.Debug("Drift schedule exists; updating configuration", "scheduleId", scheduleID)
	return handle.Update(ctx, client.ScheduleUpdateOptions{
		DoUpdate: func(input client.ScheduleUpdateInput) (*client.ScheduleUpdate, error) {
			schedule := input.Description.Schedule
			schedule.Spec = &spec
			schedule.Action = action

			if schedule.Policy == nil {
				schedule.Policy = &client.SchedulePolicies{}
			}
			schedule.Policy.Overlap = enums.SCHEDULE_OVERLAP_POLICY_SKIP

			return &client.ScheduleUpdate{
				Schedule: &schedule,
			}, nil
		},
	})
}
