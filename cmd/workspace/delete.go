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
	"github.com/tofee-iac/tofee/pkg/tofeeerrors"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

func newDeleteCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "delete",
		Short: "Delete a workspace",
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
					Msg:   tofeeerrors.ErrUnableToCreateClient,
				}
			}
			defer c.Close()

			updateOptions := client.UpdateWorkflowOptions{
				UpdateName:   workflows.StackWorkflowDeleteUpdate,
				WaitForStage: client.WorkflowUpdateStageAccepted,
			}

			startWorkflowOp := c.NewWithStartWorkflowOperation(
				workflows.StackStartWorkflowOptions(workspaceName),
				workflows.StackWorkflow,
				nil,
			)
			if _, err := c.UpdateWithStartWorkflow(cmd.Context(), client.UpdateWithStartWorkflowOptions{
				StartWorkflowOperation: startWorkflowOp,
				UpdateOptions:          updateOptions,
			}); err != nil {
				return fmt.Errorf("error executing the delete workspace command: %w", err)
			}

			fmt.Printf("Deleted workspace: %s\n", workspaceName)

			return nil
		},
	}
}
