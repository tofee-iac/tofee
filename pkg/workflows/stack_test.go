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
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

const (
	testWorkspaceID        = "workspace:test"
	testSavedPlanID        = "plan:saved"
	testPolicyID           = "current"
	testNewState           = "new state"
	testLockOwner          = "owner"
	testReplacementAddress = "a.b"
	testDriftSchedule      = "@hourly"
)

const testExecutionDir = "/execution"

const testManagedState = `{"version":4,"resources":[{"mode":"managed","instances":[{}]}]}`

func workflowTestEnvironment() *testsuite.TestWorkflowEnvironment {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartWorkflowOptions(client.StartWorkflowOptions{ID: testWorkspaceID, TaskQueue: TaskQueue})
	return env
}

func TestApplyFinalisation(t *testing.T) {
	for _, tt := range []struct {
		name                       string
		succeeded, changed, rotate bool
	}{
		{"success invalidates every plan", true, true, true},
		{"success without backend write still invalidates", true, false, true},
		{"partial failure invalidates", false, true, true},
		{"failure without state changes preserves plans", false, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			revision := testRevision()
			state := &stackState{
				RevisionID: revision, ApplyInProgress: true, StateChangedDuringApply: tt.changed,
				PlanWorkflowIDs: []string{"plan:first", "plan:drift", "plan:third"},
			}
			expectedPlanIDs := slices.Clone(state.PlanWorkflowIDs)
			if tt.rotate {
				for _, id := range expectedPlanIDs {
					env.OnSignalExternalWorkflow(mock.Anything, id, "", PlanWorkflowInvalidateSignal, nil).Return(nil).Once()
				}
			}
			env.ExecuteWorkflow(func(ctx workflow.Context) (*stackState, error) {
				err := finishStackWorkflowApply(ctx, state, tt.succeeded)
				return state, err
			})
			require.NoError(t, env.GetWorkflowError())
			var got stackState
			require.NoError(t, env.GetWorkflowResult(&got))
			assert.False(t, got.ApplyInProgress)
			if tt.rotate {
				assert.NotEqual(t, revision.String(), got.RevisionID.String())
				assert.Empty(t, got.PlanWorkflowIDs)
				assert.False(t, got.StateChangedDuringApply)
			} else {
				assert.Equal(t, revision.String(), got.RevisionID.String())
				assert.Equal(t, expectedPlanIDs, got.PlanWorkflowIDs)
				env.AssertNotCalled(t, "workflow.SignalExternalWorkflow",
					mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}
			env.AssertExpectations(t)
		})
	}
}

func TestSavedPlanSource(t *testing.T) {
	for _, tt := range []struct {
		name                                         string
		owner                                        string
		stale, missingSnapshot, destroy, planDestroy bool
		errorType                                    string
	}{
		{name: "saved snapshot", owner: testWorkspaceID},
		{name: "other workspace", owner: "workspace:other", errorType: "workspace"},
		{name: "stale revision", owner: testWorkspaceID, stale: true, errorType: tofee.TypePlanUnavailable},
		{name: "missing snapshot", owner: testWorkspaceID, missingSnapshot: true, errorType: tofee.TypeInvalidPlan},
		{name: "destroy rejects ordinary plan", owner: testWorkspaceID, destroy: true, errorType: tofee.TypeInvalidPlan},
		{name: "destroy accepts destroy plan", owner: testWorkspaceID, destroy: true, planDestroy: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			revision := testRevision()
			saved := &activities.GetPlanResult{
				WorkflowID: tt.owner, RevisionID: revision, Snapshot: []byte("approved source"),
				Destroy:   tt.planDestroy,
				Variables: tofu.VariableInputs{{Value: "name=approved"}}, VariableEnvironment: map[string]string{"token": "recorded"},
			}
			if tt.stale {
				saved.RevisionID = testRevision()
			}
			if tt.missingSnapshot {
				saved.Snapshot = nil
			}
			env.OnActivity(a.GetPlan, mock.Anything, &activities.GetPlanInput{PlanID: testSavedPlanID}).Return(saved, nil).Once()
			env.ExecuteWorkflow(func(ctx workflow.Context) (*activities.GetPlanResult, error) {
				ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: time.Minute})
				source, plan, err := resolveStackWorkflowApplySource(ctx, &stackState{RevisionID: revision}, &ApplyInput{
					Snapshot: []byte("unapproved source"), PlanID: testSavedPlanID, Destroy: tt.destroy,
				})
				if err == nil && !bytes.Equal(source.Snapshot, saved.Snapshot) {
					return nil, fmt.Errorf("did not select saved snapshot")
				}
				return plan, err
			})
			err := env.GetWorkflowError()
			if tt.errorType == "" {
				require.NoError(t, err)
				var got activities.GetPlanResult
				require.NoError(t, env.GetWorkflowResult(&got))
				assert.Equal(t, *saved, got)
			} else {
				require.Error(t, err)
				if tt.errorType == "workspace" {
					assert.Contains(t, err.Error(), "another workspace")
				} else {
					var appErr *temporal.ApplicationError
					require.ErrorAs(t, err, &appErr)
					assert.Equal(t, tt.errorType, appErr.Type())
					assert.True(t, appErr.NonRetryable())
				}
			}
			env.AssertExpectations(t)
		})
	}
}

func TestWorkspaceDeletionGuards(t *testing.T) {
	for _, tt := range []struct {
		name           string
		state          stackState
		force, blocked bool
	}{
		{name: "empty workspace"},
		{name: "managed resources", state: stackState{State: []byte(testManagedState)}, blocked: true},
		{name: "force permits resources", state: stackState{State: []byte(testManagedState)}, force: true},
		{name: "corrupt state", state: stackState{State: []byte(`{`)}, blocked: true},
		{name: "apply in progress even with force", state: stackState{ApplyInProgress: true}, force: true, blocked: true},
		{name: "state locked even with force", state: stackState{LockInfo: &LockRequest{ID: "lock"}}, force: true, blocked: true},
		{name: "policy updating", state: stackState{DriftPolicyUpdating: true}, blocked: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			env.ExecuteWorkflow(func(ctx workflow.Context) error {
				return checkStackWorkflowCanBeDeleted(ctx, &tt.state, &DeleteInput{Force: tt.force})
			})
			assert.Equal(t, tt.blocked, env.GetWorkflowError() != nil)
		})
	}
}

func TestAutomaticDriftApplyGuard(t *testing.T) {
	for _, tt := range []struct {
		name              string
		policy            *DriftPolicy
		updating, blocked bool
	}{
		{name: "same apply policy", policy: &DriftPolicy{Mode: string(DriftModeApply), PolicyID: testPolicyID}},
		{name: "disabled", blocked: true},
		{name: "replaced", policy: &DriftPolicy{Mode: string(DriftModeApply), PolicyID: "new"}, blocked: true},
		{
			name: "notify mode", policy: &DriftPolicy{Mode: string(DriftModeNotify), PolicyID: testPolicyID},
			blocked: true,
		},
		{
			name: "being updated", policy: &DriftPolicy{Mode: string(DriftModeApply), PolicyID: testPolicyID},
			updating: true, blocked: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			env.ExecuteWorkflow(func(ctx workflow.Context) error {
				return stackWorkflowApplyUpdateValidator(ctx,
					&stackState{DriftPolicy: tt.policy, DriftPolicyUpdating: tt.updating}, &ApplyInput{
						PlanID:        testSavedPlanID,
						DriftPolicyID: testPolicyID,
					})
			})
			assert.Equal(t, tt.blocked, env.GetWorkflowError() != nil)
		})
	}
}

func TestDestroyWithNoState(t *testing.T) {
	for _, tt := range []struct {
		name      string
		state     stackState
		wantError bool
	}{
		{name: "never applied"},
		{name: "no state but snapshot present", state: stackState{Snapshot: []byte("source")}},
		{name: "busy workspace", state: stackState{ApplyInProgress: true}, wantError: true},
		{name: "state exists without snapshot", state: stackState{State: []byte(`{"version":4}`)}, wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			env.ExecuteWorkflow(func(ctx workflow.Context) (*PlanResult, error) {
				return stackWorkflowPlanUpdateHandler(ctx, &tt.state, &PlanInput{Destroy: true})
			})
			if tt.wantError {
				assert.Error(t, env.GetWorkflowError())
				return
			}
			require.NoError(t, env.GetWorkflowError())
			var result PlanResult
			require.NoError(t, env.GetWorkflowResult(&result))
			assert.False(t, result.HasChanges)
			assert.Empty(t, result.WorkflowID)
		})
	}
}

func TestStateWritesRespectLock(t *testing.T) {
	for _, tt := range []struct {
		name                       string
		held, supplied             string
		initial, next              string
		applying, written, changed bool
	}{
		{name: "unlocked write", next: testNewState, written: true},
		{
			name: "matching lock", held: testLockOwner, supplied: testLockOwner, next: testNewState, applying: true, written: true,
			changed: true,
		},
		{name: "stale lock", supplied: testLockOwner, next: testNewState},
		{name: "another owner", held: testLockOwner, supplied: "other", next: testNewState},
		{name: "identical state", held: testLockOwner, supplied: testLockOwner, initial: "same", next: "same", applying: true, written: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			state := &stackState{RevisionID: testRevision(), State: []byte(tt.initial), ApplyInProgress: tt.applying}
			if tt.held != "" {
				state.LockInfo = &LockRequest{ID: tt.held}
			}
			env.ExecuteWorkflow(func(ctx workflow.Context) (bool, error) {
				return stackWorkflowWriteStateUpdateHandler(ctx, state, []byte(tt.next), tt.supplied)
			})
			require.NoError(t, env.GetWorkflowError())
			var written bool
			require.NoError(t, env.GetWorkflowResult(&written))
			assert.Equal(t, tt.written, written)
			assert.Equal(t, tt.changed, state.StateChangedDuringApply)
			want := tt.initial
			if tt.written {
				want = tt.next
			}
			assert.Equal(t, want, string(state.State))
		})
	}
}

func testRevision() *uuid.UUID { value := uuid.New(); return &value }
