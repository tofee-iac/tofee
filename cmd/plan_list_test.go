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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/api/common/v1"
	"go.temporal.io/api/enums/v1"
	workflowpb "go.temporal.io/api/workflow/v1"
	"go.temporal.io/sdk/converter"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestPlanVisibilityPhase(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status enums.WorkflowExecutionStatus
		phase  string
	}{
		{"running", enums.WORKFLOW_EXECUTION_STATUS_RUNNING, tofee.PhaseReady.String()},
		{"completed", enums.WORKFLOW_EXECUTION_STATUS_COMPLETED, tofee.PhaseClosed.String()},
		{"failed", enums.WORKFLOW_EXECUTION_STATUS_FAILED, "failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			phase, err := converter.GetDefaultDataConverter().ToPayload(tofee.PhaseReady.String())
			require.NoError(t, err)
			info := &workflowpb.WorkflowExecutionInfo{
				Execution: &common.WorkflowExecution{WorkflowId: testCLIPlanID, RunId: "run"},
				Status:    tt.status, StartTime: timestamppb.Now(),
				SearchAttributes: &common.SearchAttributes{IndexedFields: map[string]*common.Payload{tofee.SA_PHASE.String(): phase}},
			}
			plan, err := planFromWorkflow(info)
			require.NoError(t, err)
			assert.Equal(t, tt.phase, plan.Phase)
			assert.Equal(t, testCLIPlanID, plan.PlanID)
			assert.Equal(t, "run", plan.RunID)
		})
	}
}
