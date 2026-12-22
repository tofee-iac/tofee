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
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func TestDriftResolution(t *testing.T) {
	for _, tt := range []struct {
		name, mode, policy string
		targets            []string
		failed             bool
	}{
		{name: "apply ready plan", mode: string(DriftModeApply), policy: "policy:current"},
		{name: "apply without policy rejected", mode: string(DriftModeApply), failed: true},
		{name: "notify each destination", mode: string(DriftModeNotify), targets: []string{"notify.one", "notify.two"}},
		{name: "notification failure", mode: string(DriftModeNotify), targets: []string{"notify.one"}, failed: true},
		{name: "invalid mode", mode: "unknown", failed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := workflowTestEnvironment()
			drift := &tofee.DriftData{PlanID: "plan:ready", WorkspaceID: testWorkspaceID, HasChanges: true}
			input := &DriftInput{Mode: tt.mode, PolicyID: tt.policy, NotifyTargets: tt.targets}
			input.CommonTimeout = CommonTimeout{Timeout: 7 * time.Minute, HeartbeatTimeout: 20 * time.Second, LockTimeout: 3 * time.Second}
			input.CommonRetryPolicy = CommonRetryPolicy{
				MaxAttempts: 3, RetryInterval: 2 * time.Second,
				RetryMaxInterval: 10 * time.Second, RetryBackoff: 1.5,
			}
			var request json.RawMessage
			if tt.mode == string(DriftModeApply) && tt.policy != "" {
				env.OnActivity(a.ApplyStackPlan, mock.Anything, mock.MatchedBy(func(input *activities.ApplyStackPlanInput) bool {
					return input.PlanID == drift.PlanID && input.WorkflowID == drift.WorkspaceID && input.RunID == "stack-run"
				})).Run(func(args mock.Arguments) {
					request = args.Get(1).(*activities.ApplyStackPlanInput).Request
				}).Return(nil).Once()
			}
			for _, target := range tt.targets {
				env.RegisterActivityWithOptions(func(context.Context, *tofee.DriftData) error { return nil },
					activity.RegisterOptions{Name: target})
			}
			for _, target := range tt.targets {
				var failure error
				if tt.failed {
					failure = temporal.NewNonRetryableApplicationError("notification unavailable", "fixture", nil)
				}
				env.OnActivity(target, mock.Anything, drift).Return(failure).Once()
			}
			env.ExecuteWorkflow(func(ctx workflow.Context) error {
				return resolveDrift(ctx, input, drift, "stack-run")
			})
			assert.Equal(t, tt.failed, env.GetWorkflowError() != nil)
			if tt.mode == string(DriftModeApply) && tt.policy != "" {
				var got ApplyInput
				require.NoError(t, json.Unmarshal(request, &got))
				assert.Equal(t, drift.PlanID, got.PlanID)
				assert.Equal(t, tt.policy, got.DriftPolicyID)
				assert.Equal(t, input.CommonTimeout, got.CommonTimeout)
				assert.Equal(t, input.CommonRetryPolicy, got.CommonRetryPolicy)
			}
			env.AssertExpectations(t)
		})
	}
}

func TestDriftPolicyChangeValidation(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		state  stackState
		policy *DriftPolicy
		failed bool
	}{
		{name: "disable"},
		{name: "delete in progress", state: stackState{DeleteRequested: true}, failed: true},
		{name: "update in progress", state: stackState{DriftPolicyUpdating: true}, failed: true},
		{name: "invalid new policy", policy: &DriftPolicy{}, failed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateDriftPolicyChange(&tt.state, tt.policy)
			assert.Equal(t, tt.failed, err != nil)
		})
	}
}

func TestDriftInputRejectsBadTimeouts(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		input *DriftInput
	}{
		{name: "nil"}, {name: "invalid input", input: &DriftInput{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := workflowTestEnvironment()
			env.ExecuteWorkflow(DriftWorkflow, tt.input)
			require.Error(t, env.GetWorkflowError())
		})
	}
}
