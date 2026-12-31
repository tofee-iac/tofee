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
	"uuid"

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

func testPlanReference() *GetPlanResult {
	revision := uuid.New()
	return &GetPlanResult{
		Plan: []byte("historical binary"), PlanFile: "historical.tfplan", ExecutionDir: "/historical",
		Details:  json.RawMessage(`{"format_version":"1.0","planned_values":{}}`),
		Snapshot: []byte("historical source"), RevisionID: &revision, Replace: []string{"a.b"},
	}
}

func TestGetPlanReferenceQuery(t *testing.T) {
	for _, tt := range []struct {
		name                       string
		forReplan, closed, missing bool
		wantType                   string
	}{
		{name: "closed reference is readable", forReplan: true, closed: true},
		{name: "open reference is readable", forReplan: true},
		{name: "ordinary apply rejects closed plan", closed: true, wantType: tofee.TypePlanUnavailable},
		{name: "expired history", forReplan: true, missing: true, wantType: tofee.TypePlanNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			response := &client.QueryWorkflowWithOptionsResponse{}
			var failure error
			saved := testPlanReference()
			if tt.missing {
				failure = serviceerror.NewNotFound("retention expired")
			} else if tt.closed && !tt.forReplan {
				response.QueryRejected = &query.QueryRejected{}
			} else {
				value := mocks.NewEncodedValue(t)
				value.On("Get", mock.Anything).Run(func(args mock.Arguments) {
					*args.Get(0).(*GetPlanResult) = *saved
				}).Return(nil).Once()
				response.QueryResult = value
			}
			c.On("QueryWorkflowWithOptions", mock.Anything, mock.MatchedBy(func(request *client.QueryWorkflowWithOptionsRequest) bool {
				condition := enums.QUERY_REJECT_CONDITION_NOT_OPEN
				if tt.forReplan {
					condition = enums.QUERY_REJECT_CONDITION_UNSPECIFIED
				}
				return request.WorkflowID == testActivityPlanID && request.QueryType == GetPlanQuery && request.QueryRejectCondition == condition
			})).Return(response, failure).Once()
			env := activityEnvironment(c, 1)
			instance := &Activities{}
			env.RegisterActivity(instance.GetPlan)
			value, err := env.ExecuteActivity(instance.GetPlan, &GetPlanInput{PlanID: testActivityPlanID, ForReplan: tt.forReplan})
			if tt.wantType != "" {
				var appErr *temporal.ApplicationError
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantType, appErr.Type())
				assert.True(t, appErr.NonRetryable())
				return
			}
			require.NoError(t, err)
			var got GetPlanResult
			require.NoError(t, value.Get(&got))
			assert.Empty(t, got.Plan)
			assert.Empty(t, got.PlanFile)
			assert.Empty(t, got.ExecutionDir)
			assert.Equal(t, saved.Details, got.Details)
			assert.Equal(t, saved.Snapshot, got.Snapshot)
			assert.Equal(t, saved.RevisionID, got.RevisionID)
			assert.Equal(t, saved.Replace, got.Replace)
		})
	}
}

func TestPlanReferenceRequiresCompleteRecord(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, missing string }{
		{name: "invalidated but complete"},
		{name: "no generated binary", missing: "binary"},
		{name: "no comparison data", missing: "details"},
		{name: "no source", missing: "snapshot"},
		{name: "no revision", missing: "revision"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			plan := testPlanReference()
			switch tt.missing {
			case "binary":
				plan.Plan = nil
			case "details":
				plan.Details = nil
			case "snapshot":
				plan.Snapshot = nil
			case "revision":
				plan.RevisionID = nil
			}
			got, err := prepareRetrievedPlan(&GetPlanInput{ForReplan: true}, plan)
			if tt.missing != "" {
				var appErr *temporal.ApplicationError
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tofee.TypeInvalidPlan, appErr.Type())
				assert.True(t, appErr.NonRetryable())
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.False(t, got.IsReady)
			assert.Empty(t, got.Plan)
		})
	}
}
