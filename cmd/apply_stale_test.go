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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
)

func TestRefreshStalePlanPreRun(t *testing.T) {
	for _, tt := range []struct {
		name                                                      string
		refresh, saved, destroy, variables, wantSnapshot, invalid bool
	}{
		{name: "ordinary saved plan ignores files", saved: true},
		{name: "refresh captures current checkout", refresh: true, saved: true, wantSnapshot: true},
		{name: "fresh apply still captures checkout", wantSnapshot: true},
		{name: "refresh needs a plan", refresh: true, invalid: true},
		{name: "destroy rejects refresh", refresh: true, saved: true, destroy: true, invalid: true},
		{name: "refresh retains recorded variables", refresh: true, saved: true, variables: true, invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var opts applyCmdOpts
			opts.RefreshStalePlan, opts.Destroy = tt.refresh, tt.destroy
			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			opts.addFlags(cmd)
			opts.addVariableFlags(cmd)
			cmd.Flags().BoolVar(&opts.RefreshStalePlan, "refresh-stale-plan", tt.refresh, "")
			var stderr bytes.Buffer
			cmd.SetErr(&stderr)
			source := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(source, "main.tf"), []byte("# current checkout"), 0o600))
			require.NoError(t, cmd.Flags().Set("file-path", source))
			if tt.variables {
				require.NoError(t, cmd.Flags().Set("var", "label=unapproved"))
			}
			var args []string
			if tt.saved {
				args = []string{"plan:reference"}
			}
			err := opts.preRunE(cmd, args)
			if tt.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tt.wantSnapshot {
				dir := t.TempDir()
				require.NoError(t, tofee.RestoreSnapshot(t.Context(), dir, opts.Snapshot))
				content, err := os.ReadFile(filepath.Join(dir, "main.tf"))
				require.NoError(t, err)
				assert.Equal(t, "# current checkout", string(content))
				assert.NotContains(t, stderr.String(), "ignored")
			} else {
				assert.Empty(t, opts.Snapshot)
				assert.Empty(t, opts.FilePath)
				assert.Contains(t, stderr.String(), "--file-path is ignored")
			}
		})
	}
}

func TestRefreshStalePlanSubmission(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary saved apply", true: "refresh saved apply"}[refresh], func(t *testing.T) {
			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			cmd.PersistentFlags().Bool("no-color", true, "")
			cmd.SetIn(strings.NewReader(""))
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			opts := &applyCmdOpts{RefreshStalePlan: refresh}
			opts.Output = string(tofu.OutputJSON)
			opts.Snapshot = []byte("client checkout snapshot")
			c := mocks.NewClient(t)
			c.On("NewWithStartWorkflowOperation", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
			mockCommandProgressEnd(t, c, 1)
			handle := mocks.NewWorkflowUpdateHandle(t)
			handle.On("UpdateID").Return("refresh-update")
			handle.On("Get", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				*args.Get(1).(**workflows.ApplyResult) = &workflows.ApplyResult{}
			}).Return(nil).Once()
			c.On("UpdateWithStartWorkflow", mock.Anything, mock.MatchedBy(func(options client.UpdateWithStartWorkflowOptions) bool {
				if options.UpdateOptions.UpdateName != workflows.StackWorkflowApplyUpdate {
					return false
				}
				input := options.UpdateOptions.Args[0].(*workflows.ApplyInput)
				assert.Equal(t, refresh, input.RefreshStalePlan)
				assert.Equal(t, "plan:reference", input.PlanID)
				if refresh {
					assert.Equal(t, opts.Snapshot, input.Snapshot)
				} else {
					assert.Empty(t, input.Snapshot)
				}
				return true
			})).Return(handle, nil).Once()
			require.NoError(t, opts.run(cmd, []string{"plan:reference"}, c, testDestroyWorkspaceName))
			assert.NotContains(t, stderr.String(), "Enter a value:")
		})
	}
}

func TestRefreshStalePlanFlagScope(t *testing.T) {
	for _, tt := range []struct {
		name  string
		apply bool
	}{
		{name: "apply exposes refresh", apply: true}, {name: "destroy remains unchanged"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			cmd := newDestroyCmd(nil)
			if tt.apply {
				cmd = newApplyCmd(nil)
			}
			assert.Equal(t, tt.apply, cmd.Flags().Lookup("refresh-stale-plan") != nil)
		})
	}
}
