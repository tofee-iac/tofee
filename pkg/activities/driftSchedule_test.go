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
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
	"go.temporal.io/sdk/temporal"
)

func TestDriftScheduleLifecycle(t *testing.T) {
	for _, tt := range []struct {
		name                                      string
		remove, missing, existing, existingPolicy bool
		jitter                                    time.Duration
	}{
		{name: "create without jitter"},
		{name: "create configured action", jitter: 25 * time.Second},
		{name: "update with absent policy", existing: true, jitter: 30 * time.Second},
		{name: "update preserves other policy settings", existing: true, existingPolicy: true, jitter: 40 * time.Second},
		{name: "delete", remove: true},
		{name: "already deleted", remove: true, missing: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			schedules := mocks.NewScheduleClient(t)
			handle := mocks.NewScheduleHandle(t)
			c.On("ScheduleClient").Return(schedules).Once()
			schedules.On("GetHandle", mock.Anything, "drift:test").Return(handle).Once()
			input := &DriftScheduleInput{
				WorkflowID: testActivityWorkspaceID, WorkflowName: "DriftWorkflowTest", TaskQueue: "drift-test-workers",
				Schedule: "*/13 * * * *", Jitter: tt.jitter,
				Argument: json.RawMessage(`{"workspace":"test","mode":"notify","policyId":"policy-test","notifyTargets":["notify.ops"]}`),
			}
			var created client.ScheduleOptions
			var updated *client.ScheduleUpdate
			var callbackErr error
			if tt.remove {
				input.Schedule = ""
				var deleteErr error
				if tt.missing {
					deleteErr = serviceerror.NewNotFound("missing")
				}
				handle.On("Delete", mock.Anything).Return(deleteErr).Once()
			} else {
				var createErr error
				if tt.existing {
					createErr = temporal.ErrScheduleAlreadyRunning
				}
				schedules.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					created = args.Get(1).(client.ScheduleOptions)
				}).Return(handle, createErr).Once()
				if tt.existing {
					previous := client.Schedule{Spec: &client.ScheduleSpec{CronExpressions: []string{"@daily"}}}
					if tt.existingPolicy {
						previous.Policy = &client.SchedulePolicies{
							Overlap: enums.SCHEDULE_OVERLAP_POLICY_ALLOW_ALL, CatchupWindow: time.Hour, PauseOnFailure: true,
						}
					}
					handle.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
						options := args.Get(1).(client.ScheduleUpdateOptions)
						updated, callbackErr = options.DoUpdate(client.ScheduleUpdateInput{
							Description: client.ScheduleDescription{Schedule: previous},
						})
					}).Return(nil).Once()
				}
			}
			env := activityEnvironment(c, 1)
			instance := &Activities{}
			env.RegisterActivity(instance.SetDriftSchedule)
			_, err := env.ExecuteActivity(instance.SetDriftSchedule, input)
			require.NoError(t, err)
			if tt.remove {
				schedules.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				handle.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
				return
			}
			wantSpec := client.ScheduleSpec{
				CronExpressions: []string{input.Schedule}, Jitter: tt.jitter, TimeZoneName: "UTC",
			}
			wantAction := &client.ScheduleWorkflowAction{
				ID: "drift-check:test", Workflow: "DriftWorkflowTest", TaskQueue: "drift-test-workers",
				Args: []any{input.Argument},
			}
			assert.Equal(t, "drift:test", created.ID)
			assert.Equal(t, wantSpec, created.Spec)
			assert.Equal(t, wantAction, created.Action)
			assert.Equal(t, enums.SCHEDULE_OVERLAP_POLICY_SKIP, created.Overlap)
			if tt.existing {
				require.NoError(t, callbackErr)
				require.NotNil(t, updated)
				require.NotNil(t, updated.Schedule)
				assert.Equal(t, &wantSpec, updated.Schedule.Spec)
				assert.Equal(t, wantAction, updated.Schedule.Action)
				require.NotNil(t, updated.Schedule.Policy)
				wantPolicy := &client.SchedulePolicies{Overlap: enums.SCHEDULE_OVERLAP_POLICY_SKIP}
				if tt.existingPolicy {
					wantPolicy.CatchupWindow = time.Hour
					wantPolicy.PauseOnFailure = true
				}
				assert.Equal(t, wantPolicy, updated.Schedule.Policy)
			}
		})
	}
}
