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

package cmd

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/tofee-iac/tofee/pkg/workflows"
	"go.temporal.io/api/query/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
)

func TestReadWorkspaceState(t *testing.T) {
	for _, tt := range []struct {
		name   string
		closed bool
	}{{name: "recorded state"}, {name: "closed workspace", closed: true}} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			response := &client.QueryWorkflowWithOptionsResponse{}
			if tt.closed {
				response.QueryRejected = &query.QueryRejected{}
			} else {
				value := mocks.NewEncodedValue(t)
				value.On("Get", mock.Anything).Run(func(args mock.Arguments) { *args.Get(0).(*[]byte) = []byte(`{"version":4}`) }).Return(nil).Once()
				response.QueryResult = value
			}
			c.On("QueryWorkflowWithOptions", mock.Anything, mock.MatchedBy(func(request *client.QueryWorkflowWithOptionsRequest) bool {
				return request.WorkflowID == "workspace:test" && request.QueryType == workflows.StackWorkflowReadStateQuery
			})).Return(response, nil).Once()
			command := &cobra.Command{}
			command.SetContext(t.Context())
			data, err := readWorkspaceState(command, c, "test")
			if tt.closed {
				assert.ErrorContains(t, err, "no longer running")
			} else {
				assert.NoError(t, err)
				assert.JSONEq(t, `{"version":4}`, string(data))
			}
		})
	}
}
