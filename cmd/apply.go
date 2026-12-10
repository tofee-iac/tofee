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
	"bufio"
	"fmt"
	"strings"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
)

type applyCmdOpts struct {
	commonOpts
	AutoApprove bool
	Destroy     bool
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

		requireApproval := !opts.AutoApprove && planID == ""

		operation := tofu.OperationApply
		if opts.Destroy {
			operation = tofu.OperationDestroy
		}

		log.Debug().Msg("Ensuring a plan exists that can be approved")
		planID, err = ensurePlan(cmd, opts, temporalOpts, workspaceName, planID)
		if err != nil {
			return err
		}
		if planID == "" {
			return nil
		}

		if requireApproval {
			log.Info().Msg("Waiting for approval for plan")
			if err := confirmApply(cmd, workspaceName, planID, operation); err != nil {
				return err
			}
		} else {
			log.Info().Str("planId", planID).Msg("Applying without interactive confirmation")
		}

		result, err := updateStackWorkflow[workflows.ApplyResult](
			cmd,
			temporalOpts,
			workspaceName,
			workflows.StackWorkflowApplyUpdate,
			&workflows.ApplyInput{
				CommonInput: opts.workflowInput(),
				Destroy:     opts.Destroy && planID == "",
				PlanID:      planID,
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

func confirmApply(cmd *cobra.Command, workspaceName, planID, operation string) error {
	if _, err := fmt.Fprintf(
		cmd.ErrOrStderr(),
		"\nApprove %s using plan %q in workspace %q?\n"+
			"Only 'yes' will be accepted.\n\nEnter a value: ",
		operation,
		planID,
		workspaceName,
	); err != nil {
		return fmt.Errorf("write approval prompt: %w", err)
	}

	scanner := bufio.NewScanner(cmd.InOrStdin())

	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Unable to read approval",
			}
		}

		return gh.FatalError{
			Msg: "Operation cancelled: approval was not provided.",
		}
	}

	if strings.TrimSpace(scanner.Text()) != "yes" {
		return gh.FatalError{
			Msg: "Operation cancelled.",
		}
	}

	return nil
}

func ensurePlan(
	cmd *cobra.Command,
	opts *applyCmdOpts,
	temporalOpts *temporal.TemporalOpts,
	workspaceName, planID string,
) (string, error) {
	if planID != "" {
		log.Debug().Str("planId", planID).Msg("Plan already exists")
		return planID, nil
	}

	log.Debug().Msg("Plan does not exist - create a plan for approval")

	planned, planErr := createPlan(
		cmd,
		temporalOpts,
		workspaceName,
		&workflows.PlanInput{
			CommonInput: opts.workflowInput(),
			Destroy:     opts.Destroy,
		},
	)

	preview := &tofu.UIResult{
		Operation: tofu.OperationPlan,
	}
	if planned != nil {
		preview.Events = planned.Events
		preview.HasChanges = &planned.HasChanges

		if planned.HasChanges {
			preview.PlanID = planned.WorkflowID
		}
	}

	if planErr != nil {
		return "", opts.renderResult(cmd, preview, planErr)
	}

	if !planned.HasChanges {
		preview.Operation = tofu.OperationApply
		if opts.Destroy {
			preview.Operation = tofu.OperationDestroy
		}

		// An empty ID with no error means there is nothing to apply.
		return "", opts.renderResult(cmd, preview, nil)
	}

	preview.Status = "succeeded"
	if err := preview.Render(
		cmd.ErrOrStderr(),
		tofu.OutputTable,
	); err != nil {
		return "", err
	}

	return planned.WorkflowID, nil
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

	cmd.Flags().BoolVar(
		&opts.AutoApprove, "auto-approve",
		viper.GetBool("auto_approve"), "Skip interactive approval of plan before applying",
	)

	return cmd
}
