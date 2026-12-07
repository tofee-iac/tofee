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
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
)

type applyCmdOpts struct {
	commonOpts
	Destroy bool
}

func applyCmd(opts *applyCmdOpts, temporalOpts *temporal.TemporalOpts) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		workspaceName, err := getWorkspaceName()
		if err != nil {
			return err
		}

		var planID string
		if len(args) > 0 {
			planID = args[0]
		}

		operation := tofu.OperationApply
		if opts.Destroy {
			operation = tofu.OperationDestroy
		}

		result, err := updateStackWorkflow[workflows.ApplyResult](
			cmd.Context(),
			temporalOpts,
			workspaceName,
			workflows.StackWorkflowApplyUpdate,
			&workflows.ApplyInput{
				Destroy:  opts.Destroy,
				FilePath: opts.FilePath,
				PlanID:   planID,
			},
			renderStreamEvent(cmd.ErrOrStderr()),
		)

		uiResult := &tofu.UIResult{
			Operation: operation,
			PlanID:    planID,
		}
		if result != nil {
			uiResult.Events = result.Events
		}

		return opts.renderResult(cmd, uiResult, err)
	}
}

func newApplyCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts applyCmdOpts

	cmd := &cobra.Command{
		Use:     "apply [plan-id]",
		Short:   "Creates or updates infrastructure",
		Args:    cobra.MaximumNArgs(1),
		PreRunE: opts.preRunE,
		RunE:    applyCmd(&opts, temporalOpts),
	}

	opts.addFlags(cmd)

	return cmd
}
