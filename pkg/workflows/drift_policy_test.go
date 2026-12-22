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
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func TestDriftPolicyValidation(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		policy DriftPolicy
		valid  bool
	}{
		{"apply", DriftPolicy{
			Schedule: testDriftSchedule, WorkspaceName: tofee.DefaultWorkspaceName,
			Mode: string(DriftModeApply),
		}, true},
		{"notify", DriftPolicy{
			Schedule: testDriftSchedule, WorkspaceName: tofee.DefaultWorkspaceName,
			Mode: string(DriftModeNotify), NotifyTargets: []string{"notify.noop"},
		}, true},
		{"missing schedule", DriftPolicy{WorkspaceName: tofee.DefaultWorkspaceName, Mode: string(DriftModeApply)}, false},
		{"negative jitter", DriftPolicy{
			Schedule: testDriftSchedule, Jitter: -time.Second,
			WorkspaceName: tofee.DefaultWorkspaceName, Mode: string(DriftModeApply),
		}, false},
		{"missing targets", DriftPolicy{
			Schedule: testDriftSchedule, WorkspaceName: tofee.DefaultWorkspaceName,
			Mode: string(DriftModeNotify),
		}, false},
		{"unknown mode", DriftPolicy{Schedule: testDriftSchedule, WorkspaceName: tofee.DefaultWorkspaceName, Mode: "unknown"}, false},
		{"missing workspace", DriftPolicy{Schedule: testDriftSchedule, Mode: string(DriftModeApply)}, false},
	} {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.Equal(t, tt.valid, tt.policy.Validate() == nil) })
	}
}

func TestDriftPolicyScheduleFailure(t *testing.T) {
	for _, disable := range []bool{false, true} {
		t.Run(fmt.Sprint(disable), func(t *testing.T) {
			env := workflowTestEnvironment()
			previous := &DriftPolicy{Schedule: testDriftSchedule, WorkspaceName: "test", Mode: string(DriftModeApply), PolicyID: "old"}
			state := &stackState{DriftPolicy: previous}
			next := &DriftPolicy{Schedule: "@daily", WorkspaceName: "test", Mode: string(DriftModeApply)}
			if disable {
				next = nil
			}
			env.OnActivity(a.SetDriftSchedule, mock.Anything,
				mock.Anything).Return(temporal.NewNonRetryableApplicationError("schedule unavailable", "fixture", nil)).Once()
			env.ExecuteWorkflow(func(ctx workflow.Context) error { return stackWorkflowConfigureDriftHandler(ctx, state, next) })
			assert.ErrorContains(t, env.GetWorkflowError(), "schedule unavailable")
			assert.Same(t, previous, state.DriftPolicy)
			assert.False(t, state.DriftPolicyUpdating)
			env.AssertExpectations(t)
		})
	}
}
