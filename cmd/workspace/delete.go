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
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	temporalSDK "go.temporal.io/sdk/temporal"
)

func newDeleteCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		Force bool
	}

	cmd := &cobra.Command{
		Use:   "delete <workspace-name>",
		Short: "Delete a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var alreadyDeleted bool
			workspaceName := tofee.FormatWorkspaceName(args[0])
			if err := tofee.ValidateWorkspaceName(workspaceName); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   err.Error(),
				}
			}

			currentWorkspace, err := getWorkspaceName()
			if err != nil {
				return err
			}

			log.Info().Str("workspace", workspaceName).Bool("force", opts.Force).
				Msg("Workspace deletion requested; infrastructure will be retained")
			if workspaceName == currentWorkspace && !opts.Force {
				return gh.FatalError{
					Msg: "Cannot delete the currently selected workspace. Select another workspace first, or use --force.",
				}
			}

			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			handler, err := c.UpdateWorkflow(cmd.Context(), client.UpdateWorkflowOptions{
				WorkflowID:   workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
				UpdateName:   workflows.StackWorkflowDeleteUpdate,
				WaitForStage: client.WorkflowUpdateStageCompleted,
				Args: []any{
					&workflows.DeleteInput{Force: opts.Force},
				},
			})
			if err != nil {
				if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
					alreadyDeleted = true
				} else {
					return gh.FatalError{
						Cause: err,
						Msg:   "Unable to trigger workspace deletion",
					}
				}
			}

			if handler != nil {
				if err := handler.Get(cmd.Context(), nil); err != nil {
					message := "Unable to delete workspace"
					if appErr, ok := errors.AsType[*temporalSDK.ApplicationError](err); ok &&
						appErr.Type() == workflows.TypeWorkspaceDeleteBlocked {
						message = appErr.Message()
					}

					return gh.FatalError{
						Cause: err,
						Msg:   message,
					}
				}
			}

			if workspaceName == currentWorkspace {
				if err := tofee.ClearWorkspaceName(); err != nil {
					return gh.FatalError{
						Cause: err,
						Msg: fmt.Sprintf(
							"Workspace %q is deleted, but its local selection could not be cleared.",
							workspaceName,
						),
					}
				}
			}

			log.Info().Str("workspace", workspaceName).Bool("alreadyDeleted", alreadyDeleted).Msg("Workspace deletion request completed")
			if alreadyDeleted {
				fmt.Printf("Workspace '%s' already deleted\n", workspaceName)
			} else {
				fmt.Printf("Deleted workspace: %s\n", workspaceName)
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(
		&opts.Force, "force",
		viper.GetBool("force"), "Allow deletion of the selected workspace or one containing managed resources; infrastructure is not destroyed",
	)

	return cmd
}
