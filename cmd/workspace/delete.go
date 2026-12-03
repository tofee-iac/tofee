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
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

func newDeleteCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "delete",
		Short: "Delete a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName := args[0]

			currentWorkspace, err := getWorkspaceName()
			if err != nil {
				return err
			}

			if workspaceName == currentWorkspace {
				return gh.FatalError{
					Cause: nil,
					Msg:   "Cannot delete the currently selected workspace. Please select a different workspace first.",
				}
			}

			c, err := temporal.NewConnection(
				append(
					temporal.ParseCobraOpts(temporalOpts),
					temporal.WithZerolog(&log.Logger),
				)...,
			)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   tofee.ErrUnableToCreateClient,
				}
			}
			defer c.Close()

			handler, err := c.UpdateWorkflow(cmd.Context(), client.UpdateWorkflowOptions{
				WorkflowID:   workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
				UpdateName:   workflows.StackWorkflowDeleteUpdate,
				WaitForStage: client.WorkflowUpdateStageCompleted,
			})
			if err != nil {
				if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Workspace '%s' already deleted\n", workspaceName)
					return nil
				}

				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to trigger workspace deletion",
				}
			}

			if err := handler.Get(cmd.Context(), nil); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to delete workspace",
				}
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted workspace: %s\n", workspaceName)

			return nil
		},
	}
}
