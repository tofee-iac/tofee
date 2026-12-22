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
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
	temporalSDK "go.temporal.io/sdk/temporal"
)

func TestDeleteWorkspaceAfterDestroy(t *testing.T) {
	for _, tt := range []struct {
		name                    string
		destroy, remove, failed bool
	}{
		{name: "ordinary apply never deletes", remove: true},
		{name: "destroy without deletion flag", destroy: true},
		{name: "successful deletion clears selection", destroy: true, remove: true},
		{name: "rejected deletion preserves selection", destroy: true, remove: true, failed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original, err := tofee.TofeeDirPath()
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, tofee.SetTofeePath(original)) })
			require.NoError(t, tofee.SetTofeePath(t.TempDir()))
			require.NoError(t, tofee.SetWorkspaceName(testDestroyWorkspaceName))
			c := mocks.NewClient(t)
			if tt.destroy && tt.remove {
				handle := mocks.NewWorkflowUpdateHandle(t)
				c.On("UpdateWorkflow", mock.Anything, mock.MatchedBy(func(options client.UpdateWorkflowOptions) bool {
					return options.WorkflowID == testDestroyWorkflowID && options.UpdateName == workflows.StackWorkflowDeleteUpdate &&
						len(options.Args) == 1 && !options.Args[0].(*workflows.DeleteInput).Force
				})).Return(handle, nil).Once()
				var failure error
				if tt.failed {
					failure = errors.New("workspace busy")
				}
				handle.On("Get", mock.Anything, mock.Anything).Return(failure).Once()
			}
			err = (&applyCmdOpts{Destroy: tt.destroy, DeleteWorkspace: tt.remove}).deleteWorkspaceIfRequested(
				&cobra.Command{}, c, testDestroyWorkspaceName,
			)
			assert.Equal(t, tt.failed, err != nil)
			got, readErr := tofee.GetWorkspaceName()
			require.NoError(t, readErr)
			want := testDestroyWorkspaceName
			if tt.destroy && tt.remove && !tt.failed {
				want = tofee.DefaultWorkspaceName
			}
			assert.Equal(t, want, got)
		})
	}
}

func TestDestroyCommandFlow(t *testing.T) {
	for _, tt := range []struct {
		name                 string
		changes, applyFailed bool
		operations           []string
	}{
		{
			name: "successful destroy deletes workspace", changes: true,
			operations: []string{workflows.StackWorkflowPlanUpdate, workflows.StackWorkflowApplyUpdate, workflows.StackWorkflowDeleteUpdate},
		},
		{
			name:       "no changes still deletes workspace",
			operations: []string{workflows.StackWorkflowPlanUpdate, workflows.StackWorkflowDeleteUpdate},
		},
		{
			name: "failed apply never deletes workspace", changes: true, applyFailed: true,
			operations: []string{workflows.StackWorkflowPlanUpdate, workflows.StackWorkflowApplyUpdate},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original, err := tofee.TofeeDirPath()
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, tofee.SetTofeePath(original)) })
			require.NoError(t, tofee.SetTofeePath(t.TempDir()))
			require.NoError(t, tofee.SetWorkspaceName(testDestroyWorkspaceName))

			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			cmd.PersistentFlags().Bool("no-color", true, "")
			cmd.SetIn(strings.NewReader("yes\n"))
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			opts := &applyCmdOpts{Destroy: true, DeleteWorkspace: true}
			opts.Output = string(tofu.OutputJSON)

			c := mocks.NewClient(t)
			operationCount := 1
			if tt.changes {
				operationCount++
			}
			c.On("NewWithStartWorkflowOperation", mock.Anything, mock.Anything, mock.Anything).
				Return(nil).Times(operationCount)
			mockCommandProgressEnd(t, c, operationCount)
			var operations []string
			planHandle := mocks.NewWorkflowUpdateHandle(t)
			planHandle.On("UpdateID").Return("test-plan")
			planHandle.On("Get", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				result := &workflows.PlanResult{HasChanges: tt.changes}
				if tt.changes {
					result.WorkflowID = testDestroyPlanID
				}
				*args.Get(1).(**workflows.PlanResult) = result
			}).Return(nil).Once()
			c.On("UpdateWithStartWorkflow", mock.Anything, mock.MatchedBy(func(options client.UpdateWithStartWorkflowOptions) bool {
				return options.UpdateOptions.UpdateName == workflows.StackWorkflowPlanUpdate &&
					options.UpdateOptions.Args[0].(*workflows.PlanInput).Destroy
			})).Run(func(mock.Arguments) {
				operations = append(operations, workflows.StackWorkflowPlanUpdate)
			}).Return(planHandle, nil).Once()

			if tt.changes {
				applyHandle := mocks.NewWorkflowUpdateHandle(t)
				applyHandle.On("UpdateID").Return("test-apply")
				var applyErr error
				if tt.applyFailed {
					applyErr = temporalSDK.NewNonRetryableApplicationError("apply failed", tofee.TypeApplyFailed, nil)
				}
				applyHandle.On("Get", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					if !tt.applyFailed {
						*args.Get(1).(**workflows.ApplyResult) = &workflows.ApplyResult{}
					}
				}).Return(applyErr).Once()
				c.On("UpdateWithStartWorkflow", mock.Anything, mock.MatchedBy(func(options client.UpdateWithStartWorkflowOptions) bool {
					if options.UpdateOptions.UpdateName != workflows.StackWorkflowApplyUpdate {
						return false
					}
					input := options.UpdateOptions.Args[0].(*workflows.ApplyInput)
					return input.Destroy && input.PlanID == testDestroyPlanID
				})).Run(func(mock.Arguments) {
					operations = append(operations, workflows.StackWorkflowApplyUpdate)
				}).Return(applyHandle, nil).Once()
			}

			deletion := mock.MatchedBy(func(options client.UpdateWorkflowOptions) bool {
				return options.WorkflowID == testDestroyWorkflowID && options.UpdateName == workflows.StackWorkflowDeleteUpdate
			})
			if !tt.applyFailed {
				handle := mocks.NewWorkflowUpdateHandle(t)
				handle.On("Get", mock.Anything, mock.Anything).Return(nil).Once()
				c.On("UpdateWorkflow", mock.Anything, deletion).Run(func(mock.Arguments) {
					operations = append(operations, workflows.StackWorkflowDeleteUpdate)
				}).Return(handle, nil).Once()
			}

			err = opts.run(cmd, nil, c, testDestroyWorkspaceName)
			expectedStatus := tofu.StatusSucceeded
			if tt.applyFailed {
				expectedStatus = tofu.StatusFailed
				assert.ErrorContains(t, err, "apply failed")
				c.AssertNotCalled(t, "UpdateWorkflow", mock.Anything, deletion)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.operations, operations)
			workspace, readErr := tofee.GetWorkspaceName()
			require.NoError(t, readErr)
			expectedWorkspace := tofee.DefaultWorkspaceName
			if tt.applyFailed {
				expectedWorkspace = testDestroyWorkspaceName
			}
			assert.Equal(t, expectedWorkspace, workspace)
			var result tofu.UIResult
			require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
			assert.Equal(t, tofu.OperationDestroy, result.Operation)
			assert.Equal(t, expectedStatus, result.Status)
			if !tt.changes {
				require.NotNil(t, result.HasChanges)
				assert.False(t, *result.HasChanges)
				assert.NotContains(t, stderr.String(), "Enter a value:")
			}
		})
	}
}
