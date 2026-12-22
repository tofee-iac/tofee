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

package state

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/workflows"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/query/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
)

const (
	testBackendWorkflowID = "workspace:staging"
)

func TestReadState(t *testing.T) {
	for _, tt := range []struct {
		name            string
		data            []byte
		missing, closed bool
		status          int
	}{
		{name: "recorded state", data: []byte(`{"version":4}`), status: http.StatusOK},
		{name: "empty state", status: http.StatusNotFound},
		{name: "missing workspace", missing: true, status: http.StatusNotFound},
		{name: "closed workspace", closed: true, status: http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			response := &client.QueryWorkflowWithOptionsResponse{}
			var queryErr error
			if tt.missing {
				queryErr = serviceerror.NewNotFound("workspace missing")
			} else if tt.closed {
				response.QueryRejected = &query.QueryRejected{Status: enums.WORKFLOW_EXECUTION_STATUS_COMPLETED}
			} else {
				value := mocks.NewEncodedValue(t)
				value.On("Get", mock.Anything).Run(func(args mock.Arguments) { *args.Get(0).(*[]byte) = tt.data }).Return(nil).Once()
				response.QueryResult = value
			}
			c.On("QueryWorkflowWithOptions", mock.Anything, mock.MatchedBy(func(request *client.QueryWorkflowWithOptionsRequest) bool {
				return request.WorkflowID == testBackendWorkflowID && request.QueryType == workflows.StackWorkflowReadStateQuery &&
					request.QueryRejectCondition == enums.QUERY_REJECT_CONDITION_NOT_OPEN
			})).Return(response, queryErr).Once()
			backend := &StateBackend{temporalClient: c}
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/state/staging", http.NoBody)
			request.SetPathValue("workspace", "staging")
			recorder := httptest.NewRecorder()
			backend.readState(recorder, request)
			assert.Equal(t, tt.status, recorder.Code)
			if tt.status == http.StatusOK {
				assert.JSONEq(t, string(tt.data), recorder.Body.String())
			}
		})
	}
}

func TestWriteState(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		written    bool
		status     int
	}{
		{"accepted", `{"version":4}`, true, http.StatusOK},
		{"lock mismatch", `{"version":4}`, false, http.StatusConflict},
		{"empty body", "", false, http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			if tt.body != "" {
				handle := mocks.NewWorkflowUpdateHandle(t)
				c.On("UpdateWorkflow", mock.Anything, mock.MatchedBy(func(options client.UpdateWorkflowOptions) bool {
					return options.WorkflowID == testBackendWorkflowID && options.UpdateName == workflows.StackWorkflowWriteStateUpdate &&
						len(options.Args) == 2 && string(options.Args[0].([]byte)) == tt.body && options.Args[1] == "owner"
				})).Return(handle, nil).Once()
				handle.On("Get", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { *args.Get(1).(*bool) = tt.written }).Return(nil).Once()
			}
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/state/staging?ID=owner", strings.NewReader(tt.body))
			request.SetPathValue("workspace", "staging")
			recorder := httptest.NewRecorder()
			(&StateBackend{temporalClient: c}).writeState(recorder, request)
			assert.Equal(t, tt.status, recorder.Code)
		})
	}
}

func TestLockAndUnlockResponses(t *testing.T) {
	for _, tt := range []struct {
		name                       string
		unlock, acquired, released bool
		body                       string
		status                     int
	}{
		{name: "lock acquired", acquired: true, body: `{"ID":"owner"}`, status: http.StatusOK},
		{name: "lock conflict returns owner", body: `{"ID":"new"}`, status: http.StatusLocked},
		{name: "unlock succeeds", unlock: true, released: true, body: `{"ID":"owner"}`, status: http.StatusOK},
		{name: "unlock conflict", unlock: true, body: `{"ID":"other"}`, status: http.StatusConflict},
		{name: "invalid JSON", body: `{`, status: http.StatusBadRequest},
		{name: "missing lock ID", unlock: true, body: `{}`, status: http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := mocks.NewClient(t)
			if tt.status != http.StatusBadRequest {
				handle := mocks.NewWorkflowUpdateHandle(t)
				updateName := workflows.StackWorkflowLockStateUpdate
				if tt.unlock {
					updateName = workflows.StackWorkflowUnlockStateUpdate
				}
				c.On("UpdateWorkflow", mock.Anything, mock.MatchedBy(func(options client.UpdateWorkflowOptions) bool {
					return options.WorkflowID == testBackendWorkflowID && options.UpdateName == updateName
				})).Return(handle, nil).Once()
				handle.On("Get", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					if tt.unlock {
						*args.Get(1).(*workflows.UnlockResult) = workflows.UnlockResult{Released: tt.released}
					} else {
						*args.Get(1).(*workflows.LockResult) = workflows.LockResult{
							Acquired:     tt.acquired,
							ExistingLock: &workflows.LockRequest{ID: "owner"},
						}
					}
				}).Return(nil).Once()
			}
			request := httptest.NewRequestWithContext(t.Context(), "LOCK", "/state/staging", strings.NewReader(tt.body))
			request.SetPathValue("workspace", "staging")
			recorder := httptest.NewRecorder()
			backend := &StateBackend{temporalClient: c}
			if tt.unlock {
				backend.unlockState(recorder, request)
			} else {
				backend.lockState(recorder, request)
			}
			require.Equal(t, tt.status, recorder.Code)
			if tt.status == http.StatusLocked {
				assert.Contains(t, recorder.Body.String(), `"ID":"owner"`)
			}
		})
	}
}
