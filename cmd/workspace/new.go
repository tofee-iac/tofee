/*
 * Copyright 2026 Toforal authors <https://github.com/toforal/toforal/graphs/contributors>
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
	"github.com/toforal/toforal/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

func newNewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "new",
		Short: "Create a new workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName := args[0]

			c, err := temporal.NewConnection(
				temporal.WithZerolog(&log.Logger),
			)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to create client",
				}
			}
			defer c.Close()

			workflowOptions := client.StartWorkflowOptions{
				TaskQueue: workflows.TaskQueue,
				ID:        workspaceName,
			}

			log.Info().
				Str("workspace-name", workspaceName).
				Msg("Creating new workspace")

			we, err := c.ExecuteWorkflow(cmd.Context(), workflowOptions, workflows.StackWorkflowName)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to create workspace",
				}
			}

			fmt.Println(we.GetID())
			fmt.Println(we.GetRunID())

			return nil
		},
	}
}
