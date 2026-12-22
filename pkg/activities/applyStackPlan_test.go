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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
	"go.temporal.io/sdk/temporal"
)

func TestApplyStackPlanActivity(t *testing.T) {
	for _, tt := range []struct {
		name            string
		missing, failed bool
	}{
		{name: "reattach to existing update"}, {name: "submit missing update", missing: true}, {name: "failed update", failed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			request := json.RawMessage(`{"planId":"plan:test","driftPolicyId":"policy:current","timeout":420000000000,"maxAttempts":3}`)
			var submitted client.UpdateWorkflowOptions
			existing := mocks.NewWorkflowUpdateHandle(t)
			var getErr error
			if tt.missing {
				getErr = serviceerror.NewNotFound("update missing")
			}
			if tt.failed {
				getErr = temporal.NewApplicationError("provider failed", "fixture")
			}
			existing.On("Get", mock.Anything, mock.Anything).Return(getErr).Once()
			c.On("GetWorkflowUpdateHandle", client.GetWorkflowUpdateHandleOptions{
				WorkflowID: testActivityWorkspaceID,
				RunID:      testActivityRunID, UpdateID: "apply:plan:test",
			}).Return(existing).Once()
			if tt.missing {
				created := mocks.NewWorkflowUpdateHandle(t)
				created.On("Get", mock.Anything, mock.Anything).Return(nil).Once()
				c.On("UpdateWorkflow", mock.Anything, mock.MatchedBy(func(input client.UpdateWorkflowOptions) bool {
					return input.WorkflowID == testActivityWorkspaceID && input.RunID == testActivityRunID &&
						input.UpdateID == "apply:plan:test" && input.UpdateName == ApplyStackPlanUpdate
				})).Run(func(args mock.Arguments) {
					submitted = args.Get(1).(client.UpdateWorkflowOptions)
				}).Return(created, nil).Once()
			}
			env := activityEnvironment(c, 1)
			instance := &Activities{}
			env.RegisterActivity(instance.ApplyStackPlan)
			_, err := env.ExecuteActivity(instance.ApplyStackPlan, &ApplyStackPlanInput{
				WorkflowID: testActivityWorkspaceID,
				RunID:      testActivityRunID, PlanID: testActivityPlanID, Request: request,
			})
			if tt.missing {
				assert.Equal(t, client.WorkflowUpdateStageAccepted, submitted.WaitForStage)
				require.Len(t, submitted.Args, 1)
				assert.Equal(t, request, submitted.Args[0])
			} else {
				c.AssertNotCalled(t, "UpdateWorkflow", mock.Anything, mock.Anything)
			}
			if tt.failed {
				var failure *temporal.ApplicationError
				require.ErrorAs(t, err, &failure)
				assert.Equal(t, tofee.TypeApplyFailed, failure.Type())
				assert.True(t, failure.NonRetryable())
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
