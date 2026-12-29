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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/query/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
	"go.temporal.io/sdk/temporal"
)

func TestGetPlanActivity(t *testing.T) {
	for _, tt := range []struct {
		name                          string
		missing, closed, ready, empty bool
		kind                          string
	}{
		{name: "ready", ready: true},
		{name: "not ready", kind: tofee.TypePlanNotReady},
		{name: "closed", closed: true, kind: tofee.TypePlanUnavailable},
		{name: "missing", missing: true, kind: tofee.TypePlanNotFound},
		{name: "empty saved artifact", ready: true, empty: true, kind: tofee.TypeInvalidPlan},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			response := &client.QueryWorkflowWithOptionsResponse{}
			var queryErr error
			if tt.missing {
				queryErr = serviceerror.NewNotFound("missing")
			} else if tt.closed {
				response.QueryRejected = &query.QueryRejected{}
			} else {
				value := mocks.NewEncodedValue(t)
				value.On("Get", mock.Anything).Run(func(args mock.Arguments) {
					result := args.Get(0).(*GetPlanResult)
					result.IsReady = tt.ready
					result.Replace = []string{"terraform_data.replaced"}
					if !tt.empty {
						result.Plan = []byte("saved plan")
					}
				}).Return(nil).Once()
				response.QueryResult = value
			}
			c.On("QueryWorkflowWithOptions", mock.Anything, mock.MatchedBy(func(input *client.QueryWorkflowWithOptionsRequest) bool {
				return input.WorkflowID == testActivityPlanID && input.QueryType == GetPlanQuery &&
					input.QueryRejectCondition == enums.QUERY_REJECT_CONDITION_NOT_OPEN
			})).Return(response, queryErr).Once()
			env := activityEnvironment(c, 1)
			instance := &Activities{}
			env.RegisterActivity(instance.GetPlan)
			result, err := env.ExecuteActivity(instance.GetPlan, &GetPlanInput{PlanID: testActivityPlanID})
			if tt.kind != "" {
				var failure *temporal.ApplicationError
				require.ErrorAs(t, err, &failure)
				assert.Equal(t, tt.kind, failure.Type())
				assert.Equal(t, tt.ready || tt.missing || tt.closed, failure.NonRetryable())
			} else {
				require.NoError(t, err)
				var plan GetPlanResult
				require.NoError(t, result.Get(&plan))
				assert.Equal(t, []byte("saved plan"), plan.Plan)
				assert.Equal(t, []string{"terraform_data.replaced"}, plan.Replace)
			}
		})
	}
}
