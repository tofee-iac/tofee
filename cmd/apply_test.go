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
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/contrib/workflowstreams"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/mocks"
	"google.golang.org/protobuf/proto"
)

const (
	testDestroyWorkspaceName = "selected"
	testDestroyWorkflowID    = "workspace:selected"
	testDestroyPlanID        = "plan:destroy"
)

func TestConfirmApply(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, answer string
		approved     bool
	}{
		{"yes", "yes\n", true},
		{"trimmed yes", " yes \n", true},
		{"no", "no\n", false},
		{"uppercase", "YES\n", false},
		{"noninteractive EOF", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := &cobra.Command{}
			cmd.SetIn(strings.NewReader(tt.answer))
			var output bytes.Buffer
			cmd.SetErr(&output)
			err := confirmApply(cmd, "test", "plan:approved", tofu.OperationApply)
			assert.Equal(t, tt.approved, err == nil)
			assert.Contains(t, output.String(), "plan:approved")
			assert.Contains(t, output.String(), "Only 'yes'")
		})
	}
}

func TestEnsureSavedPlan(t *testing.T) {
	t.Parallel()
	for _, destroy := range []bool{false, true} {
		name := "apply"
		if destroy {
			name = "destroy"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cmd := &cobra.Command{}
			var output bytes.Buffer
			cmd.SetErr(&output)
			id, err := ensurePlan(cmd, &applyCmdOpts{Destroy: destroy}, nil, "test", "plan:saved")
			assert.NoError(t, err)
			assert.Equal(t, "plan:saved", id)
			assert.Empty(t, output.String())
		})
	}
}

func mockCommandProgressEnd(t *testing.T, c *mocks.Client, count int) {
	t.Helper()
	payload, err := converter.GetDefaultDataConverter().ToPayload(tofu.StreamEvent{End: true})
	require.NoError(t, err)
	data, err := proto.Marshal(payload)
	require.NoError(t, err)
	handle := mocks.NewWorkflowUpdateHandle(t)
	handle.On("RunID").Return("test-run").Times(count)
	handle.On("Get", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		*args.Get(1).(*workflowstreams.PollResult) = workflowstreams.PollResult{
			Items: []workflowstreams.WireItem{{Data: base64.StdEncoding.EncodeToString(data)}},
		}
	}).Return(nil).Times(count)
	c.On("UpdateWorkflow", mock.Anything, mock.MatchedBy(func(options client.UpdateWorkflowOptions) bool {
		return options.WorkflowID == testDestroyWorkflowID && options.UpdateName == workflowstreams.PollUpdateName
	})).Return(handle, nil).Times(count)
}
