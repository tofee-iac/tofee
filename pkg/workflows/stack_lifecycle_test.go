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
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

func TestSavedPlanApplyContinuesAsNew(t *testing.T) {
	for _, tt := range []struct {
		name    string
		refresh bool
	}{
		{name: "ordinary saved plan"}, {name: "refresh-only saved plan", refresh: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			revision := testRevision()
			variables := tofu.VariableInputs{{Value: "name=approved"}}
			environment := map[string]string{"token": "recorded"}
			saved := &activities.GetPlanResult{
				WorkflowID: testWorkspaceID, RevisionID: revision, Snapshot: []byte("approved configuration"),
				Plan: []byte("approved binary"), Variables: variables, VariableEnvironment: environment, RefreshOnly: tt.refresh,
			}
			env.OnActivity(a.GetPlan, mock.Anything, &activities.GetPlanInput{PlanID: testSavedPlanID}).Return(saved, nil).Once()
			env.OnActivity(a.Clone, mock.Anything, &activities.CloneInput{Snapshot: saved.Snapshot}).
				Return(&activities.CloneResult{Dir: testExecutionDir}, nil).Once()
			env.OnActivity(a.Init, mock.Anything, mock.MatchedBy(func(input *activities.InitInput) bool {
				return input.Dir == testExecutionDir && input.WorkflowID == testWorkspaceID && assert.ObjectsAreEqual(variables, input.Variables) &&
					assert.ObjectsAreEqual(environment, input.VariableEnvironment)
			})).Return(nil).Once()
			events := tofu.UIEvents{{Type: tofu.MessageApplyComplete}}
			env.OnActivity(a.Apply, mock.Anything, mock.MatchedBy(func(input *activities.ApplyInput) bool {
				return bytes.Equal(input.Plan, saved.Plan) && assert.ObjectsAreEqual(variables, input.Variables) &&
					assert.ObjectsAreEqual(environment, input.VariableEnvironment)
			})).Return(events, nil).Once()
			env.OnActivity(a.Prune, mock.Anything, testExecutionDir).Return(nil).Once()
			env.OnSignalExternalWorkflow(mock.Anything, testSavedPlanID, "", PlanWorkflowInvalidateSignal, nil).Return(nil).Once()
			completed := false
			env.RegisterDelayedCallback(func() {
				env.UpdateWorkflow(StackWorkflowApplyUpdate, "test-apply", &testsuite.TestUpdateCallback{
					OnAccept: func() {}, OnReject: func(err error) { assert.NoError(t, err) },
					OnComplete: func(value any, err error) {
						assert.NoError(t, err)
						completed = true
						result, ok := value.(*ApplyResult)
						require.True(t, ok)
						assert.Equal(t, events, result.Events)
						assert.Equal(t, tt.refresh, result.RefreshOnly)
					},
				}, &ApplyInput{PlanID: testSavedPlanID})
			}, time.Millisecond)
			env.ExecuteWorkflow(StackWorkflow, &stackState{
				RevisionID: revision, Snapshot: []byte("old configuration"),
				PlanWorkflowIDs: []string{testSavedPlanID},
			})
			assert.True(t, completed)
			var continuation *workflow.ContinueAsNewError
			require.ErrorAs(t, env.GetWorkflowError(), &continuation)
			var carried stackState
			require.NoError(t, converter.GetDefaultDataConverter().FromPayloads(continuation.Input, &carried))
			assert.Equal(t, saved.Snapshot, carried.Snapshot)
			assert.Equal(t, variables, carried.Variables)
			assert.Equal(t, environment, carried.VariableEnvironment)
			assert.NotEqual(t, revision.String(), carried.RevisionID.String())
			assert.Empty(t, carried.PlanWorkflowIDs)
			assert.False(t, carried.ApplyInProgress)
			assert.False(t, carried.ContinueAsNewRequested)
			env.AssertExpectations(t)
		})
	}
}
