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

package workspace

import (
	"fmt"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/enums/v1"
)

func newNewCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "new <workspace-name>",
		Short: "Create a new workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName := tofee.FormatWorkspaceName(args[0])
			if err := tofee.ValidateWorkspaceName(workspaceName); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   err.Error(),
				}
			}

			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			log.Info().
				Str("workspace", workspaceName).
				Msg("Creating new workspace")

			workspaceList, err := getWorkflows(cmd.Context(), c, temporalOpts.Namespace, workspaceName)
			if err != nil {
				return err
			}

			for _, w := range workspaceList {
				if w.Active {
					return gh.FatalError{
						Msg: fmt.Sprintf("Workspace %q already exists", w.Name),
					}
				}
			}

			startOptions := workflows.StackStartWorkflowOptions(workspaceName)
			startOptions.WorkflowIDConflictPolicy = enums.WORKFLOW_ID_CONFLICT_POLICY_FAIL
			startOptions.WorkflowExecutionErrorWhenAlreadyStarted = true

			if _, err := c.ExecuteWorkflow(
				cmd.Context(),
				startOptions,
				workflows.StackWorkflow,
				nil,
			); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to create workspace",
				}
			}

			if err := tofee.SetWorkspaceName(workspaceName); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to set workspace name",
				}
			}

			log.Info().Str("workspace", workspaceName).Msg("Workspace start requested and local selection saved")
			fmt.Printf("Created workspace: %s\n", workspaceName)

			return nil
		},
	}
}
