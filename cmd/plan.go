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
	"fmt"

	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
)

type planCmdOpts struct {
	FilePath string
}

func planCmd(opts *planCmdOpts, temporalOpts *temporal.TemporalOpts) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		workspaceName := "default"

		result, err := updateStackWorkflow[workflows.PlanResult](
			cmd.Context(),
			temporalOpts,
			workspaceName,
			workflows.StackWorkflowPlanUpdate,
			&workflows.PlanInput{
				FilePath: opts.FilePath,
			},
		)
		if err != nil {
			return err
		}

		fmt.Printf("%+v\n", result.WorkflowID)

		return nil
	}
}

func newPlanCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts planCmdOpts

	cmd := &cobra.Command{
		Use:     "plan",
		Short:   "Generate an execution plan",
		PreRunE: resolveFilePathFlag(&opts.FilePath),
		RunE:    planCmd(&opts, temporalOpts),
	}

	addFilePathFlag(cmd, &opts.FilePath)

	return cmd
}
