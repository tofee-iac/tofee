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
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
)

func newNewCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "new <workspace-name>",
		Short: "Create a new workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName := args[0]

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

			log.Info().
				Str("workspace-name", workspaceName).
				Msg("Creating new workspace")

			if _, err := c.ExecuteWorkflow(
				cmd.Context(),
				workflows.StackStartWorkflowOptions(workspaceName),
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

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created workspace: %s\n", workspaceName)

			return nil
		},
	}
}
