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
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

const testApprovedPlanDetails = `{"format_version":"1.0","terraform_version":"1.13.13","planned_values":{},` +
	`"output_changes":{"name":{"actions":["update"],"before":"old","after":"approved"}}}`

const testReplacementPlanDetails = `{"format_version":"1.0","terraform_version":"1.13.14","planned_values":{},` +
	`"output_changes":{"name":{"actions":["update"],"before":"old","after":"approved"}}}`
const testReplanDirectory = "/replan"

type versionRecoveryTestCase struct {
	name, details, wantError                                                  string
	destroy, refresh, noChanges, planFailure, secondMismatch, ordinaryFailure bool
}

func TestSavedPlanVersionRecovery(t *testing.T) {
	for _, tt := range []versionRecoveryTestCase{
		{name: "equivalent replacement", details: testReplacementPlanDetails},
		{name: "destroy replacement", details: testReplacementPlanDetails, destroy: true},
		{name: "refresh-only replacement", details: testReplacementPlanDetails, refresh: true},
		{
			name: "changed replacement requires approval", details: `{"format_version":"1.0","planned_values":{}}`,
			wantError: "Review plan plan:",
		},
		{name: "missing comparison data requires approval", wantError: "Review plan plan:"},
		{name: "no changes closes replacement", noChanges: true, wantError: "Replacement plan has no changes"},
		{name: "replan failure", planFailure: true, wantError: "replan failed"},
		{name: "second mismatch stops", details: testReplacementPlanDetails, secondMismatch: true, wantError: "different engine"},
		{name: "other failures do not replan", ordinaryFailure: true, wantError: "provider unavailable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			env.RegisterWorkflow(PlanWorkflow)
			state := &stackState{
				RevisionID: testRevision(), Snapshot: []byte("previous snapshot"),
				PlanWorkflowIDs: []string{testSavedPlanID},
			}
			saved := &activities.GetPlanResult{
				WorkflowID: testWorkspaceID, RevisionID: state.RevisionID, Snapshot: []byte("approved snapshot"),
				Plan: []byte("old binary"), Details: json.RawMessage(testApprovedPlanDetails),
				Destroy: tt.destroy, RefreshOnly: tt.refresh, Variables: tofu.VariableInputs{{Value: "label=approved"}},
				VariableEnvironment: map[string]string{"credential": "captured"},
			}
			if !tt.destroy && !tt.refresh {
				saved.Replace = []string{testReplacementAddress}
			}
			replacement := *saved
			replacement.Plan = []byte("replacement binary")
			replacement.Details = json.RawMessage(tt.details)
			replacement.Snapshot = []byte("replacement snapshot")
			input := &ApplyInput{PlanID: testSavedPlanID, Destroy: tt.destroy}
			input.CommonTimeout = CommonTimeout{Timeout: 7 * time.Minute, HeartbeatTimeout: 20 * time.Second, LockTimeout: 3 * time.Second}
			input.CommonRetryPolicy = CommonRetryPolicy{MaxAttempts: 1}
			env.OnActivity(a.GetPlan, mock.Anything, &activities.GetPlanInput{PlanID: testSavedPlanID}).Return(saved, nil).Once()
			env.OnActivity(a.Clone, mock.Anything, &activities.CloneInput{Snapshot: saved.Snapshot}).
				Return(&activities.CloneResult{Dir: testExecutionDir}, nil).Once()
			expectReplanInit(t, env, saved, testExecutionDir)
			env.OnActivity(a.Prune, mock.Anything, testExecutionDir).Return(nil).Once()
			firstFailure := temporal.NewNonRetryableApplicationError("different engine", tofee.TypePlanVersionMismatch, nil)
			if tt.ordinaryFailure {
				firstFailure = temporal.NewNonRetryableApplicationError("provider unavailable", tofee.TypeApplyFailed, nil)
			}
			env.OnActivity(a.Apply, mock.Anything, mock.MatchedBy(func(request *activities.ApplyInput) bool {
				return bytes.Equal(request.Plan, saved.Plan)
			})).Return(nil, firstFailure).Once()
			var replacementID string
			willApply := tt.wantError == "" || tt.secondMismatch
			if !tt.ordinaryFailure {
				env.SetOnChildWorkflowStartedListener(func(info *workflow.Info, _ workflow.Context, args converter.EncodedValues) {
					replacementID = info.WorkflowExecution.ID
					var childState PlanState
					require.NoError(t, args.Get(&childState))
					assert.Equal(t, saved.Snapshot, childState.Snapshot)
					assert.Equal(t, saved.Variables, childState.Variables)
					assert.Equal(t, saved.VariableEnvironment, childState.VariableEnvironment)
					assert.Equal(t, saved.Replace, childState.Replace)
					assert.Equal(t, saved.RevisionID, childState.RevisionID)
					assert.Equal(t, saved.Destroy, childState.Destroy)
					assert.Equal(t, saved.RefreshOnly, childState.RefreshOnly)
					assert.True(t, childState.UseRecordedEnvironment)
					assert.Equal(t, "test-apply", childState.OperationID)
					assert.Equal(t, input.CommonTimeout, childState.CommonTimeout)
					assert.Equal(t, input.RetryPolicy(), childState.RetryPolicy)
				})
				expectReplacementPlan(t, env, saved, &replacement, !tt.noChanges, tt.planFailure)
			}
			if willApply {
				env.OnActivity(a.GetPlan, mock.Anything, mock.MatchedBy(func(request *activities.GetPlanInput) bool {
					return request.PlanID != testSavedPlanID
				})).Run(func(args mock.Arguments) {
					assert.Equal(t, replacementID, args.Get(1).(*activities.GetPlanInput).PlanID)
				}).Return(&replacement, nil).Once()
				var secondFailure error
				if tt.secondMismatch {
					secondFailure = firstFailure
				}
				env.OnActivity(a.Apply, mock.Anything, mock.MatchedBy(func(request *activities.ApplyInput) bool {
					return bytes.Equal(request.Plan, replacement.Plan) && request.Dir == testExecutionDir &&
						request.OperationID == "test-apply" && assert.ObjectsAreEqual(saved.Variables, request.Variables) &&
						assert.ObjectsAreEqual(saved.VariableEnvironment, request.VariableEnvironment)
				})).Return(tofu.UIEvents{{Type: tofu.MessageApplyComplete}}, secondFailure).Once()
			}
			if tt.wantError == "" {
				env.OnSignalExternalWorkflow(mock.Anything, testSavedPlanID, "", PlanWorkflowInvalidateSignal, nil).Return(nil).Once()
			}
			runVersionRecoveryUpdate(t, env, state, input, tt, &replacementID)
			var got stackState
			require.NoError(t, env.GetWorkflowResult(&got))
			assertVersionRecoveryState(t, tt, &got, saved, &replacement, replacementID)
			env.AssertExpectations(t)
		})
	}
}

func runVersionRecoveryUpdate(
	t *testing.T,
	env *testsuite.TestWorkflowEnvironment,
	state *stackState,
	input *ApplyInput,
	tt versionRecoveryTestCase,
	replacementID *string,
) {
	t.Helper()
	completed := false
	env.RegisterDelayedCallback(func() {
		env.UpdateWorkflow(StackWorkflowApplyUpdate, "test-apply", &testsuite.TestUpdateCallback{
			OnAccept: func() {}, OnReject: func(err error) { assert.NoError(t, err) },
			OnComplete: func(value any, err error) {
				completed = true
				if tt.wantError != "" {
					require.ErrorContains(t, err, tt.wantError)
					return
				}
				require.NoError(t, err)
				result, ok := value.(*ApplyResult)
				require.True(t, ok)
				assert.Equal(t, tt.refresh, result.RefreshOnly)
			},
		}, input)
	}, time.Millisecond)
	env.RegisterDelayedCallback(func() {
		if completed && *replacementID != "" && tt.wantError != "" && !tt.noChanges && !tt.planFailure {
			require.NoError(t, env.SignalWorkflowByID(*replacementID, PlanWorkflowInvalidateSignal, nil))
		}
	}, time.Second)
	env.ExecuteWorkflow(func(ctx workflow.Context) (*stackState, error) {
		done := false
		err := workflow.SetUpdateHandler(ctx, StackWorkflowApplyUpdate, func(ctx workflow.Context, request *ApplyInput) (*ApplyResult, error) {
			result, err := stackWorkflowApplyUpdateHandler(ctx, state, request)
			done = true
			return result, err
		})
		if err != nil {
			return nil, err
		}
		if err := workflow.Await(ctx, func() bool { return done && workflow.AllHandlersFinished(ctx) }); err != nil {
			return nil, err
		}
		return state, nil
	})
	require.NoError(t, env.GetWorkflowError())
	assert.True(t, completed)
}

func assertVersionRecoveryState(
	t *testing.T,
	tt versionRecoveryTestCase,
	got *stackState,
	saved, replacement *activities.GetPlanResult,
	replacementID string,
) {
	t.Helper()
	assert.False(t, got.ApplyInProgress)
	if tt.wantError == "" {
		assert.Equal(t, replacement.Snapshot, got.Snapshot)
		assert.Equal(t, replacement.Variables, got.Variables)
		assert.Equal(t, replacement.VariableEnvironment, got.VariableEnvironment)
		assert.NotEqual(t, saved.RevisionID, got.RevisionID)
		assert.Empty(t, got.PlanWorkflowIDs)
		assert.True(t, got.ContinueAsNewRequested)
	} else {
		assert.Equal(t, saved.RevisionID, got.RevisionID)
		assert.Equal(t, []byte("previous snapshot"), got.Snapshot)
		assert.Contains(t, got.PlanWorkflowIDs, testSavedPlanID)
		if !tt.ordinaryFailure && !tt.noChanges {
			assert.Contains(t, got.PlanWorkflowIDs, replacementID)
		}
		if tt.noChanges {
			assert.NotContains(t, got.PlanWorkflowIDs, replacementID)
		}
		assert.False(t, got.ContinueAsNewRequested)
	}
}

func expectReplanInit(t *testing.T, env *testsuite.TestWorkflowEnvironment, saved *activities.GetPlanResult, dir string) {
	t.Helper()
	env.OnActivity(a.Init, mock.Anything, mock.MatchedBy(func(input *activities.InitInput) bool {
		return input.Dir == dir && input.WorkflowID == saved.WorkflowID &&
			assert.ObjectsAreEqual(saved.Variables, input.Variables) &&
			assert.ObjectsAreEqual(saved.VariableEnvironment, input.VariableEnvironment)
	})).Return(nil).Once()
}

func expectReplacementPlan(
	t *testing.T,
	env *testsuite.TestWorkflowEnvironment,
	saved, replacement *activities.GetPlanResult,
	hasChanges, failed bool,
) {
	t.Helper()
	env.OnActivity(a.Clone, mock.Anything, &activities.CloneInput{Snapshot: saved.Snapshot}).
		Return(&activities.CloneResult{Dir: testReplanDirectory}, nil).Once()
	expectReplanInit(t, env, saved, testReplanDirectory)
	env.OnActivity(a.Snapshot, mock.Anything, &activities.SnapshotInput{Dir: testReplanDirectory}).Return(replacement.Snapshot, nil).Once()
	var failure error
	if failed {
		failure = temporal.NewNonRetryableApplicationError("replan failed", tofee.TypePlanFailed, nil)
	}
	env.OnActivity(a.Plan, mock.Anything, mock.MatchedBy(func(input *activities.PlanInput) bool {
		return input.Dir == testReplanDirectory && input.Destroy == saved.Destroy && input.RefreshOnly == saved.RefreshOnly &&
			assert.ObjectsAreEqual(saved.Replace, input.Replace) && assert.ObjectsAreEqual(saved.Variables, input.Variables) &&
			assert.ObjectsAreEqual(saved.VariableEnvironment, input.VariableEnvironment)
	})).Return(&activities.PlanResult{
		Plan: replacement.Plan, Details: replacement.Details, HasChanges: hasChanges,
	}, failure).Once()
	env.OnActivity(a.Prune, mock.Anything, testReplanDirectory).Return(nil).Once()
}

func TestApplyDoesNotRecoverAfterStateChanges(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(map[bool]string{false: "no saved plan", true: "state changed"}[changed], func(t *testing.T) {
			env := workflowTestEnvironment()
			failure := temporal.NewNonRetryableApplicationError("different engine", tofee.TypePlanVersionMismatch, nil)
			env.OnActivity(a.Apply, mock.Anything, mock.Anything).Return(nil, failure).Once()
			var saved *activities.GetPlanResult
			if changed {
				saved = &activities.GetPlanResult{}
			}
			env.ExecuteWorkflow(func(ctx workflow.Context) error {
				ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: time.Minute})
				_, _, err := executeStackWorkflowApply(
					ctx, &stackState{StateChangedDuringApply: changed}, &ApplyInput{}, saved, &activities.ApplyInput{},
				)
				return err
			})
			var appErr *temporal.ApplicationError
			require.ErrorAs(t, env.GetWorkflowError(), &appErr)
			assert.Equal(t, tofee.TypePlanVersionMismatch, appErr.Type())
			env.AssertExpectations(t)
		})
	}
}
