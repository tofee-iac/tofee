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

func TestGetStackSnapshotActivity(t *testing.T) {
	for _, tt := range []struct {
		name                       string
		missing, empty, noRevision bool
		kind                       string
	}{
		{name: "snapshot and revision"},
		{name: "missing workspace", missing: true, kind: tofee.TypeWorkspaceUnavailable},
		{name: "no snapshot", empty: true, kind: tofee.TypeSnapshotUnavailable},
		{
			name: "no revision", noRevision: true,
			kind: tofee.TypeRevisionIDNotSet,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			var queryErr error
			var response *client.QueryWorkflowWithOptionsResponse
			if tt.missing {
				queryErr = serviceerror.NewNotFound("missing")
			} else {
				value := mocks.NewEncodedValue(t)
				value.On("Get", mock.Anything).Run(func(args mock.Arguments) {
					target := args.Get(0).(*GetStackSnapshotResult)
					if !tt.empty {
						target.Snapshot = []byte("configuration")
					}
					if !tt.noRevision {
						target.RevisionID = new(uuid.New())
					}
					target.RunID = "stack-run"
				}).Return(nil).Once()
				response = &client.QueryWorkflowWithOptionsResponse{QueryResult: value}
			}
			c.On("QueryWorkflowWithOptions", mock.Anything, mock.MatchedBy(func(request *client.QueryWorkflowWithOptionsRequest) bool {
				return request.WorkflowID == testActivityWorkspaceID && request.QueryType == GetSnapshotQuery
			})).Return(response, queryErr).Once()
			env := activityEnvironment(c, 1)
			instance := &Activities{}
			env.RegisterActivity(instance.GetStackSnapshot)
			value, err := env.ExecuteActivity(instance.GetStackSnapshot, testActivityWorkspaceID)
			if tt.kind != "" {
				var failure *temporal.ApplicationError
				require.ErrorAs(t, err, &failure)
				assert.Equal(t, tt.kind, failure.Type())
				assert.True(t, failure.NonRetryable())
			} else {
				require.NoError(t, err)
				var result GetStackSnapshotResult
				require.NoError(t, value.Get(&result))
				assert.Equal(t, []byte("configuration"), result.Snapshot)
				assert.NotNil(t, result.RevisionID)
				assert.Equal(t, "stack-run", result.RunID)
			}
		})
	}
}
