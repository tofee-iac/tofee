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
	"errors"
	"fmt"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
	temporalSDK "go.temporal.io/sdk/temporal"
)

func newDestroyCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	opts := applyCmdOpts{
		Destroy: true,
	}

	cmd := &cobra.Command{
		Use:     "destroy [plan-id]",
		Short:   "Destroy previously-created infrastructure",
		Args:    cobra.MaximumNArgs(1),
		PreRunE: opts.preRunE,
		RunE:    applyCmd(&opts, temporalOpts),
	}

	opts.addExecutionFlags(cmd)
	opts.addVariableFlags(cmd)

	cmd.Flags().BoolVar(
		&opts.AutoApprove, "auto-approve",
		viper.GetBool("auto_approve"), "Skip interactive approval of plan before applying",
	)

	cmd.Flags().BoolVar(
		&opts.DeleteWorkspace, "delete-workspace",
		viper.GetBool("delete_workspace"),
		"Delete the workspace after successfully destroying its infrastructure",
	)

	return cmd
}

func deleteDestroyedWorkspace(cmd *cobra.Command, c client.Client, workspaceName string) error {
	l := log.With().Str("workspace", workspaceName).Logger()
	l.Info().Msg("Deleting workspace after destroy")

	handler, err := c.UpdateWorkflow(cmd.Context(), client.UpdateWorkflowOptions{
		WorkflowID:   workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
		UpdateName:   workflows.StackWorkflowDeleteUpdate,
		WaitForStage: client.WorkflowUpdateStageCompleted,
		Args: []any{
			&workflows.DeleteInput{
				Force: false,
			},
		},
	})
	if err == nil {
		err = handler.Get(cmd.Context(), nil)
	}

	if err != nil {
		msg := fmt.Sprintf("Destroy completed, but unable to delete workspace %q", workspaceName)
		if appErr, ok := errors.AsType[*temporalSDK.ApplicationError](err); ok &&
			appErr.Type() == workflows.TypeWorkspaceDeleteBlocked {
			msg += ": " + appErr.Message()
		}

		return gh.FatalError{
			Cause: err,
			Msg:   msg,
		}
	}

	if err := tofee.ClearWorkspaceName(); err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Workspace %q is deleted, but its local selection could not be cleared", workspaceName),
		}
	}

	l.Info().Msg("Workspace deletion accepted and local selection cleared")
	return nil
}

func (opts *applyCmdOpts) deleteWorkspaceIfRequested(cmd *cobra.Command, c client.Client, workspaceName string) error {
	if opts.Destroy && opts.DeleteWorkspace {
		return deleteDestroyedWorkspace(cmd, c, workspaceName)
	}

	return nil
}
