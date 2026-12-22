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
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
	"go.temporal.io/sdk/temporal"
)

func TestRegisterStackPlanActivity(t *testing.T) {
	for _, tt := range []struct {
		name    string
		missing bool
	}{
		{name: "register plan"}, {name: "workspace disappeared", missing: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			handle := mocks.NewWorkflowUpdateHandle(t)
			var updateErr error
			if tt.missing {
				updateErr = serviceerror.NewNotFound("missing")
			} else {
				handle.On("Get", mock.Anything, mock.Anything).Return(nil).Once()
			}
			revision := new(uuid.New())
			c.On("UpdateWorkflow", mock.Anything, mock.MatchedBy(func(input client.UpdateWorkflowOptions) bool {
				return input.WorkflowID == testActivityWorkspaceID && input.UpdateID == "register:plan:test" &&
					input.UpdateName == RegisterStackPlanUpdate &&
					len(input.Args) == 2 && input.Args[0] == testActivityPlanID && assert.ObjectsAreEqual(revision, input.Args[1])
			})).Return(handle, updateErr).Once()
			env := activityEnvironment(c, 1)
			instance := &Activities{}
			env.RegisterActivity(instance.RegisterStackPlan)
			_, err := env.ExecuteActivity(instance.RegisterStackPlan, testActivityWorkspaceID, testActivityPlanID, revision)
			if tt.missing {
				var failure *temporal.ApplicationError
				require.ErrorAs(t, err, &failure)
				assert.Equal(t, tofee.TypeWorkspaceUnavailable, failure.Type())
				assert.True(t, failure.NonRetryable())
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
