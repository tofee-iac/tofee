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
	"strings"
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

const (
	testStaleWorkspaceSnapshot  = "workspace snapshot before refresh"
	testCurrentCheckoutSnapshot = "current merged checkout"
	testRefreshedSnapshot       = "initialised refreshed checkout"
	testOtherReadyPlan          = "plan:other-ready"
)

func TestRefreshStalePlanWithinOriginalUpdate(t *testing.T) {
	for _, tt := range []struct {
		name, details, wantError                      string
		current, noChanges, planFailure, applyFailure bool
	}{
		{name: "stale reference uses latest revision", details: testReplacementPlanDetails},
		{name: "valid reference also refreshes", details: testReplacementPlanDetails, current: true},
		{name: "changed actions need review", details: `{"format_version":"1.0","planned_values":{}}`, wantError: "Review plan "},
		{name: "missing comparison details", wantError: "Review plan "},
		{name: "no changes closes new plan", noChanges: true, wantError: "Replacement plan has no changes"},
		{name: "new planning fails", planFailure: true, wantError: "replan failed"},
		{name: "new apply fails normally", details: testReplacementPlanDetails, applyFailure: true, wantError: "refreshed apply failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			env.RegisterWorkflow(PlanWorkflow)
			currentRevision := testRevision()
			state := &stackState{
				RevisionID: currentRevision, Snapshot: []byte(testStaleWorkspaceSnapshot),
				PlanWorkflowIDs: []string{testOtherReadyPlan},
			}
			reference := &activities.GetPlanResult{
				WorkflowID: testWorkspaceID, RevisionID: testRevision(), Snapshot: []byte("old approved source"),
				Details:   json.RawMessage(strings.Replace(testApprovedPlanDetails, `"planned_values":{}`, `"planned_values":{"old":true}`, 1)),
				Variables: tofu.VariableInputs{{Value: "label=reviewed"}}, VariableEnvironment: map[string]string{"api_key": "saved"},
				Replace: []string{testReplacementAddress},
			}
			if tt.current {
				reference.RevisionID = currentRevision
			}
			replacement := *reference
			replacement.Plan = []byte("fresh executable plan")
			replacement.RevisionID = currentRevision
			replacement.Snapshot = []byte(testRefreshedSnapshot)
			replacement.Details = json.RawMessage(tt.details)
			input := &ApplyInput{PlanID: testSavedPlanID, RefreshStalePlan: true, Snapshot: []byte(testCurrentCheckoutSnapshot)}
			input.MaxAttempts = 1
			input.CommonTimeout = CommonTimeout{Timeout: 8 * time.Minute, LockTimeout: time.Second}
			env.OnActivity(a.GetPlan, mock.Anything, &activities.GetPlanInput{
				PlanID: testSavedPlanID, ForReplan: true,
			}).Return(reference, nil).Once()
			var replacementID string
			expectStaleRefreshChild(t, env, input, reference, currentRevision.String(), &replacementID)
			source := *reference
			source.Snapshot = input.Snapshot
			expectReplacementPlan(t, env, &source, &replacement, !tt.noChanges, tt.planFailure)
			willApply := tt.wantError == "" || tt.applyFailure
			if willApply {
				expectRefreshedApply(t, env, &replacement, tt.applyFailure)
			}
			if tt.wantError == "" {
				env.OnSignalExternalWorkflow(mock.Anything, testOtherReadyPlan, "", PlanWorkflowInvalidateSignal, nil).Return(nil).Once()
			}
			fixture := versionRecoveryTestCase{wantError: tt.wantError, noChanges: tt.noChanges, planFailure: tt.planFailure}
			runVersionRecoveryUpdate(t, env, state, input, fixture, &replacementID)
			var got stackState
			require.NoError(t, env.GetWorkflowResult(&got))
			assert.False(t, got.ApplyInProgress)
			if tt.wantError == "" {
				assert.Equal(t, replacement.Snapshot, got.Snapshot)
				assert.Equal(t, reference.Variables, got.Variables)
				assert.Equal(t, reference.VariableEnvironment, got.VariableEnvironment)
				assert.NotEqual(t, currentRevision, got.RevisionID)
				assert.Empty(t, got.PlanWorkflowIDs)
				assert.True(t, got.ContinueAsNewRequested)
			} else {
				assert.Equal(t, currentRevision, got.RevisionID)
				assert.Equal(t, []byte(testStaleWorkspaceSnapshot), got.Snapshot)
				assert.Contains(t, got.PlanWorkflowIDs, testOtherReadyPlan)
				assert.NotContains(t, got.PlanWorkflowIDs, testSavedPlanID)
				assert.False(t, got.ContinueAsNewRequested)
			}
			env.AssertExpectations(t)
		})
	}
}

func expectStaleRefreshChild(
	t *testing.T,
	env *testsuite.TestWorkflowEnvironment,
	input *ApplyInput,
	reference *activities.GetPlanResult,
	revision string,
	planID *string,
) {
	t.Helper()
	env.SetOnChildWorkflowStartedListener(func(info *workflow.Info, _ workflow.Context, args converter.EncodedValues) {
		*planID = info.WorkflowExecution.ID
		var request PlanState
		require.NoError(t, args.Get(&request))
		assert.Equal(t, []byte(testCurrentCheckoutSnapshot), request.Snapshot)
		assert.Equal(t, revision, request.RevisionID.String())
		assert.Equal(t, reference.Variables, request.Variables)
		assert.Equal(t, reference.VariableEnvironment, request.VariableEnvironment)
		assert.Equal(t, reference.Replace, request.Replace)
		assert.Equal(t, input.CommonTimeout, request.CommonTimeout)
		assert.Equal(t, "test-apply", request.OperationID)
		assert.True(t, request.UseRecordedEnvironment)
	})
}

func expectRefreshedApply(t *testing.T, env *testsuite.TestWorkflowEnvironment, replacement *activities.GetPlanResult, failed bool) {
	t.Helper()
	env.OnActivity(a.GetPlan, mock.Anything, mock.MatchedBy(func(request *activities.GetPlanInput) bool {
		return request.PlanID != testSavedPlanID && !request.ForReplan
	})).Return(replacement, nil).Once()
	env.OnActivity(a.Clone, mock.Anything, &activities.CloneInput{Snapshot: replacement.Snapshot}).
		Return(&activities.CloneResult{Dir: testExecutionDir}, nil).Once()
	expectReplanInit(t, env, replacement, testExecutionDir)
	env.OnActivity(a.Prune, mock.Anything, testExecutionDir).Return(nil).Once()
	var failure error
	if failed {
		failure = temporal.NewNonRetryableApplicationError("refreshed apply failed", tofee.TypeApplyFailed, nil)
	}
	env.OnActivity(a.Apply, mock.Anything, mock.MatchedBy(func(request *activities.ApplyInput) bool {
		return bytes.Equal(request.Plan, replacement.Plan) && request.Dir == testExecutionDir &&
			request.OperationID == "test-apply" && assert.ObjectsAreEqual(replacement.Variables, request.Variables) &&
			assert.ObjectsAreEqual(replacement.VariableEnvironment, request.VariableEnvironment)
	})).Return(tofu.UIEvents{{Type: tofu.MessageApplyComplete}}, failure).Once()
}

func TestStaleRefreshReferenceGuards(t *testing.T) {
	for _, tt := range []struct {
		name                                     string
		differentWorkspace, destroy, refreshOnly bool
	}{
		{name: "another workspace", differentWorkspace: true},
		{name: "destroy reference", destroy: true},
		{name: "refresh-only reference", refreshOnly: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			owner := testWorkspaceID
			if tt.differentWorkspace {
				owner = "workspace:another"
			}
			env.OnActivity(a.GetPlan, mock.Anything, &activities.GetPlanInput{PlanID: testSavedPlanID, ForReplan: true}).
				Return(&activities.GetPlanResult{WorkflowID: owner, Destroy: tt.destroy, RefreshOnly: tt.refreshOnly}, nil).Once()
			env.ExecuteWorkflow(func(ctx workflow.Context) error {
				ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: time.Minute})
				_, err := refreshStackWorkflowApplyPlan(ctx, &stackState{RevisionID: testRevision()}, &ApplyInput{PlanID: testSavedPlanID})
				return err
			})
			var appErr *temporal.ApplicationError
			require.ErrorAs(t, env.GetWorkflowError(), &appErr)
			assert.Equal(t, tofee.TypeInvalidPlan, appErr.Type())
			assert.True(t, appErr.NonRetryable())
			env.AssertExpectations(t)
		})
	}
}

func TestStaleRefreshInputValidation(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		input ApplyInput
		valid bool
	}{
		{name: "explicit refresh", input: ApplyInput{RefreshStalePlan: true, PlanID: testSavedPlanID, Snapshot: []byte("checkout")}, valid: true},
		{name: "saved apply unchanged", input: ApplyInput{PlanID: testSavedPlanID}, valid: true},
		{name: "missing current checkout", input: ApplyInput{RefreshStalePlan: true, PlanID: testSavedPlanID}},
		{name: "missing plan ID", input: ApplyInput{RefreshStalePlan: true, Snapshot: []byte("checkout")}},
		{name: "destroy", input: ApplyInput{RefreshStalePlan: true, PlanID: testSavedPlanID, Destroy: true}},
		{name: "automatic drift", input: ApplyInput{RefreshStalePlan: true, PlanID: testSavedPlanID, DriftPolicyID: testPolicyID}},
		{name: "import", input: ApplyInput{RefreshStalePlan: true, PlanID: testSavedPlanID, Import: &tofu.ImportInput{}}},
		{name: "state move", input: ApplyInput{RefreshStalePlan: true, PlanID: testSavedPlanID, Move: &tofu.StateMoveInput{}}},
		{name: "state push", input: ApplyInput{RefreshStalePlan: true, PlanID: testSavedPlanID, Push: &tofu.StatePushInput{}}},
		{name: "state removal", input: ApplyInput{
			RefreshStalePlan: true, PlanID: testSavedPlanID, RemoveAddresses: []string{testReplacementAddress},
		}},
		{name: "provider replacement", input: ApplyInput{
			RefreshStalePlan: true, PlanID: testSavedPlanID, ReplaceProvider: &tofu.StateReplaceProviderInput{},
		}},
		{name: "untaint", input: ApplyInput{RefreshStalePlan: true, PlanID: testSavedPlanID, Untaint: &tofu.UntaintInput{}}},
	} {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.Equal(t, tt.valid, tt.input.Validate() == nil) })
	}
}
