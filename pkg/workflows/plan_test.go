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

package workflows

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/activities"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
)

func TestPlanWorkflowInvalidation(t *testing.T) {
	for _, tt := range []struct {
		name             string
		duringGeneration bool
	}{
		{name: "ready plan closes normally"}, {name: "invalidation cancels generation", duringGeneration: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			env.SetStartWorkflowOptions(client.StartWorkflowOptions{ID: "plan:test", TaskQueue: TaskQueue})
			state := &PlanState{
				WorkflowID: testWorkspaceID, RevisionID: testRevision(),
				Snapshot:               []byte("source"),
				UseRecordedEnvironment: true, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1},
			}
			clone := env.OnActivity(a.Clone, mock.Anything, mock.Anything).Return(&activities.CloneResult{Dir: testExecutionDir}, nil).Once()
			if tt.duringGeneration {
				clone.After(time.Hour)
			} else {
				env.OnActivity(a.Init, mock.Anything, mock.Anything).Return(nil).Once()
				env.OnActivity(a.Snapshot, mock.Anything, mock.Anything).Return([]byte("captured source"), nil).Once()
				env.OnActivity(a.Plan, mock.Anything, mock.Anything).Return(&activities.PlanResult{
					Plan:       []byte("binary"),
					HasChanges: true,
				}, nil).Once()
				env.OnActivity(a.Prune, mock.Anything, testExecutionDir).Return(nil).Once()
				env.OnSignalExternalWorkflow(mock.Anything, testWorkspaceID, "", mock.Anything, mock.Anything).Return(nil).Once()
			}
			env.RegisterDelayedCallback(func() { env.SignalWorkflow(PlanWorkflowInvalidateSignal, nil) }, time.Second)
			env.ExecuteWorkflow(PlanWorkflow, state)
			assert.NoError(t, env.GetWorkflowError())
			env.AssertExpectations(t)
		})
	}
}

func TestPlanWorkflowActivityFailure(t *testing.T) {
	for _, tt := range []struct {
		name     string
		failInit bool
	}{
		{name: "clone failure"}, {name: "init failure prunes execution directory", failInit: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			env.SetStartWorkflowOptions(client.StartWorkflowOptions{ID: "plan:test", TaskQueue: TaskQueue})
			failure := temporal.NewNonRetryableApplicationError("invalid configuration", "fixture", nil)
			if tt.failInit {
				env.OnActivity(a.Clone, mock.Anything, mock.Anything).Return(&activities.CloneResult{Dir: testExecutionDir}, nil).Once()
				env.OnActivity(a.Init, mock.Anything, mock.Anything).Return(failure).Once()
				env.OnActivity(a.Prune, mock.Anything, testExecutionDir).Return(nil).Once()
			} else {
				env.OnActivity(a.Clone, mock.Anything, mock.Anything).Return(nil, failure).Once()
			}
			env.ExecuteWorkflow(PlanWorkflow, &PlanState{
				WorkflowID: testWorkspaceID, RevisionID: testRevision(), Snapshot: []byte("source"), UseRecordedEnvironment: true,
			})
			require.Error(t, env.GetWorkflowError())
			assert.Contains(t, env.GetWorkflowError().Error(), "invalid configuration")
			env.AssertExpectations(t)
		})
	}
}
