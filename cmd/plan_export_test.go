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
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/mock"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	"go.temporal.io/api/common/v1"
	"go.temporal.io/api/enums/v1"
	workflowpb "go.temporal.io/api/workflow/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/mocks"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanExportDirectory(t *testing.T) {
	for _, exists := range []bool{false, true} {
		t.Run(fmt.Sprint(exists), func(t *testing.T) {
			directory := t.TempDir()
			if !exists {
				directory = filepath.Join(directory, "export")
			}
			command := newPlanExportCmd(nil)
			require.NoError(t, command.Flags().Set("directory", directory))
			err := command.PreRunE(command, []string{testCLIPlanID})
			assert.Equal(t, exists, err != nil)
			assert.Error(t, command.ValidateArgs(nil))
			assert.NoError(t, command.ValidateArgs([]string{testCLIPlanID}))
		})
	}
}

func TestPlanExportArtifacts(t *testing.T) {
	const incomplete = "no complete artifacts"
	for _, tt := range []struct {
		name, mode, errorText                          string
		variables, noPlan, noSnapshot, corruptSnapshot bool
	}{
		{name: "recorded inputs", mode: workflows.PlanModeApply, variables: true},
		{name: "destroy plan without variable overrides", mode: workflows.PlanModeDestroy},
		{name: "missing binary", mode: workflows.PlanModeApply, noPlan: true, errorText: incomplete},
		{name: "missing snapshot", mode: workflows.PlanModeApply, noSnapshot: true, errorText: incomplete},
		{name: "corrupt snapshot", mode: workflows.PlanModeApply, corruptSnapshot: true, errorText: "Error extracting configuration snapshot"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{
				"main.tf":               `variable "size" {}`,
				"modules/child/main.tf": `output "name" { value = "test" }`,
				"inputs.auto.tfvars":    `size = "small"`,
			}
			source := t.TempDir()
			for name, contents := range files {
				path := filepath.Join(source, filepath.FromSlash(name))
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
				require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
			}
			snapshot, err := tofee.CreateClientSnapshot(t.Context(), source)
			require.NoError(t, err)
			binaryPlan := []byte{0, 1, 2, 255}
			state := workflows.PlanState{Snapshot: snapshot, Plan: binaryPlan}
			if tt.variables {
				state.Variables = tofu.VariableInputs{
					{Value: "size=large"}, {FileName: "override.tfvars.json", Contents: []byte(`{"size":"medium"}`)},
				}
				state.VariableEnvironment = map[string]string{"token": "dummy-token"}
			}
			if tt.noPlan {
				state.Plan = nil
			}
			if tt.noSnapshot {
				state.Snapshot = nil
			}
			if tt.corruptSnapshot {
				state.Snapshot = []byte("not a snapshot")
			}
			revision := new(uuid.New())
			state.RevisionID = revision
			created := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
			fields := make(map[string]*common.Payload)
			for name, value := range map[tofee.AttributeName]string{
				tofee.SA_PLAN_WORKSPACE: "staging", tofee.SA_REVISION_ID: revision.String(), tofee.SA_PLAN_MODE: tt.mode,
			} {
				fields[name.String()], err = converter.GetDefaultDataConverter().ToPayload(value)
				require.NoError(t, err)
			}
			info := &workflowpb.WorkflowExecutionInfo{
				Execution: &common.WorkflowExecution{WorkflowId: testCLIPlanID, RunId: "plan-run"},
				Status:    enums.WORKFLOW_EXECUTION_STATUS_COMPLETED, StartTime: timestamppb.New(created),
				SearchAttributes: &common.SearchAttributes{IndexedFields: fields},
			}
			c := mocks.NewClient(t)
			c.On("ListWorkflow", mock.Anything, mock.MatchedBy(func(request *workflowservice.ListWorkflowExecutionsRequest) bool {
				return request.Namespace == "test-namespace" &&
					strings.Contains(request.Query, tofee.SA_PLAN_WORKSPACE.String()+" = 'staging'") &&
					!strings.Contains(request.Query, "ExecutionStatus")
			})).Return(&workflowservice.ListWorkflowExecutionsResponse{Executions: []*workflowpb.WorkflowExecutionInfo{info}}, nil).Once()
			value := mocks.NewEncodedValue(t)
			value.On("Get", mock.Anything).Run(func(args mock.Arguments) {
				*args.Get(0).(*workflows.PlanState) = state
			}).Return(nil).Once()
			c.On("QueryWorkflow", mock.Anything, testCLIPlanID, "plan-run", workflows.PlanWorkflowGetPlanQuery).Return(value, nil).Once()
			destination := filepath.Join(t.TempDir(), "export")
			opts := &planExportOpts{Directory: destination}
			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			var output bytes.Buffer
			cmd.SetOut(&output)
			before := time.Now().UTC()
			err = opts.run(cmd, c, "test-namespace", "staging", testCLIPlanID)
			after := time.Now().UTC()
			if tt.errorText != "" {
				var fatal gh.FatalError
				require.ErrorAs(t, err, &fatal)
				assert.Contains(t, fatal.Msg, tt.errorText)
				assert.NoFileExists(t, filepath.Join(destination, tofu.PlanFile))
				assert.NoFileExists(t, filepath.Join(destination, "metadata.json"))
				assert.Empty(t, output.String())
				if tt.noPlan || tt.noSnapshot {
					assert.NoDirExists(t, destination)
				}
				return
			}
			require.NoError(t, err)
			exportedPlan, err := os.ReadFile(filepath.Join(destination, tofu.PlanFile))
			require.NoError(t, err)
			assert.Equal(t, binaryPlan, exportedPlan)
			for name, contents := range files {
				data, readErr := os.ReadFile(filepath.Join(destination, "configuration", filepath.FromSlash(name)))
				require.NoError(t, readErr)
				assert.Equal(t, contents, string(data))
			}
			document, err := os.ReadFile(filepath.Join(destination, "metadata.json"))
			require.NoError(t, err)
			var got metadata
			require.NoError(t, json.Unmarshal(document, &got))
			assert.WithinRange(t, got.ExportedAt, before, after)
			assert.Equal(t, metadata{
				FormatVersion: 1, PlanID: testCLIPlanID, Workspace: "staging", RevisionID: revision.String(), Mode: tt.mode,
				Variables: state.Variables, VariableEnvironment: state.VariableEnvironment,
				CreatedAt: created, ExportedAt: got.ExportedAt,
			}, got)
			assert.Equal(t, fmt.Sprintf("Tofee plan exported to %s\n", destination), output.String())
		})
	}
}
