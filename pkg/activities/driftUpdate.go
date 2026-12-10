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
	"fmt"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
)

type DriftScheduleInput struct {
	Schedule     string `json:"schedule,omitempty"`
	TaskQueue    string `json:"taskQueue"`
	WorkflowID   string `json:"workflowId"`
	WorkflowName string `json:"workflowName"`
}

func (a *Activities) SetDriftSchedule(ctx context.Context, input *DriftScheduleInput) error {
	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	schedules := activity.GetClient(ctx).ScheduleClient()
	scheduleID := fmt.Sprintf("drift:%s", input.WorkflowID)
	handle := schedules.GetHandle(ctx, scheduleID)

	if input.Schedule == "" {
		err := handle.Delete(ctx)
		if _, missing := errors.AsType[*serviceerror.NotFound](err); missing {
			return nil
		}

		return err
	}

	spec := client.ScheduleSpec{
		CronExpressions: []string{input.Schedule},
		TimeZoneName:    "UTC",
	}
	action := &client.ScheduleWorkflowAction{
		ID:        fmt.Sprintf("drift-check:%s", input.WorkflowID),
		Workflow:  input.WorkflowName,
		TaskQueue: input.TaskQueue,
		Args: []any{
			input.WorkflowID,
		},
	}

	schedule := client.ScheduleOptions{
		ID:      scheduleID,
		Spec:    spec,
		Action:  action,
		Overlap: enums.SCHEDULE_OVERLAP_POLICY_SKIP,
	}
	if _, err := schedules.Create(ctx, schedule); err != nil {
		if !errors.Is(err, temporal.ErrScheduleAlreadyRunning) {
			return err
		}
	}

	return handle.Update(ctx, client.ScheduleUpdateOptions{
		DoUpdate: func(sui client.ScheduleUpdateInput) (*client.ScheduleUpdate, error) {
			s := sui.Description.Schedule
			s.Spec = &spec
			s.Action = action
			if s.Policy == nil {
				s.Policy = &client.SchedulePolicies{}
			}
			s.Policy.Overlap = enums.SCHEDULE_OVERLAP_POLICY_SKIP

			return &client.ScheduleUpdate{
				Schedule: &s,
			}, nil
		},
	})
}
