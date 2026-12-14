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
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

func newStateMoveCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts commonOpts

	cmd := &cobra.Command{
		Use:   "mv <source> <destination>",
		Short: "Move a resource address within the selected workspace",
		Args:  cobra.ExactArgs(2),
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			return opts.preRunE(cmd, nil)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStateMutation(
				cmd,
				temporalOpts,
				&opts,
				&workflows.ApplyInput{
					Move: &tofu.StateMoveInput{
						Source:      args[0],
						Destination: args[1],
					},
				},
				tofu.OperationStateMove,
			)
		},
	}

	opts.addExecutionFlags(cmd)

	return cmd
}

func runStateMutation(
	cmd *cobra.Command,
	temporalOpts *temporal.TemporalOpts,
	opts *commonOpts,
	input *workflows.ApplyInput,
	operation string,
) error {
	workspaceName, err := getWorkspaceName()
	if err != nil {
		return err
	}

	c, err := tmprl.NewConnection(cmd, temporalOpts)
	if err != nil {
		return err
	}
	defer c.Close()

	log.Info().
		Str("workspace", workspaceName).
		Str("operation", operation).
		Int("removeAddressCount", len(input.RemoveAddresses)).
		Dur("lockTimeout", opts.LockTimeout).
		Msg("State mutation requested")

	input.CommonInput = opts.workflowInput()

	handler, operationErr := c.UpdateWorkflow(
		cmd.Context(),
		client.UpdateWorkflowOptions{
			WorkflowID:   workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
			UpdateName:   workflows.StackWorkflowApplyUpdate,
			WaitForStage: client.WorkflowUpdateStageAccepted,
			Args:         []any{input},
		},
	)

	var result *workflows.ApplyResult
	if operationErr == nil {
		operationErr = handler.Get(cmd.Context(), &result)
	}

	uiResult := &tofu.UIResult{
		Operation: operation,
	}
	if result != nil {
		uiResult.Events = result.Events
	}

	return opts.renderResult(cmd, uiResult, operationErr)
}
