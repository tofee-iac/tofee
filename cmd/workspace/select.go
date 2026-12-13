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
	"errors"
	"fmt"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
)

func newSelectCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "select <workspace-name>",
		Short: "Select a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName := tofee.FormatWorkspaceName(args[0])
			if err := tofee.ValidateWorkspaceName(workspaceName); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   err.Error(),
				}
			}
			workspaceID := workflows.GetWorkflowIDFromWorkspaceName(workspaceName)

			log.Info().Str("workspace", workspaceName).Str("workflowId", workspaceID).Msg("Checking workspace before selecting it")
			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			description, err := c.DescribeWorkflow(cmd.Context(), workspaceID, "")
			if err != nil {
				if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
					return gh.FatalError{
						Cause: err,
						Msg:   fmt.Sprintf("Workspace %q does not exist.", workspaceName),
					}
				}

				return gh.FatalError{
					Cause: err,
					Msg:   fmt.Sprintf("Unable to check workspace %q.", workspaceName),
				}
			}

			if description.Status != enums.WORKFLOW_EXECUTION_STATUS_RUNNING {
				return gh.FatalError{
					Msg: fmt.Sprintf("Workspace %q is no longer running.", workspaceName),
				}
			}

			if err := tofee.SetWorkspaceName(workspaceName); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to set workspace name",
				}
			}

			log.Info().Str("workspace", workspaceName).Msg("Workspace selected locally")
			fmt.Printf("Workspace '%s' selected\n", workspaceName)
			return nil
		},
	}
}
