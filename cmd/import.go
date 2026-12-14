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
)

func newImportCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts commonOpts

	cmd := &cobra.Command{
		Use:   "import <address> <id>",
		Short: "Import an existing resource into the workspace",
		Args:  cobra.ExactArgs(2),
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			// These arguments identify the resource, not a saved plan.
			return opts.preRunE(cmd, nil)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			address := args[0]
			id := args[1]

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
				Str("address", address).
				Dur("lockTimeout", opts.LockTimeout).
				Msg("Resource import requested")

			result, err := updateStackWorkflow[workflows.ApplyResult](
				cmd,
				c,
				workspaceName,
				workflows.StackWorkflowApplyUpdate,
				&workflows.ApplyInput{
					CommonInput: opts.workflowInput(),
					Import: &tofu.ImportInput{
						Address: address,
						ID:      id,
					},
				},
				renderStreamEvent(cmd.ErrOrStderr()),
			)

			uiResult := &tofu.UIResult{
				Operation: tofu.OperationImport,
			}
			if result != nil {
				uiResult.Events = result.Events
			}

			return opts.renderResult(cmd, uiResult, err)
		},
	}

	opts.addFlags(cmd)

	return cmd
}
