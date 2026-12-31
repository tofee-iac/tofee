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
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

type applyCmdOpts struct {
	commonOpts
	AutoApprove      bool
	Destroy          bool
	DeleteWorkspace  bool
	RefreshStalePlan bool
}

func applyCmd(opts *applyCmdOpts, temporalOpts *temporal.TemporalOpts) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		workspaceName, err := getWorkspaceName()
		if err != nil {
			return err
		}

		c, err := tmprl.NewConnection(cmd, temporalOpts)
		if err != nil {
			return err
		}
		defer c.Close()

		return opts.run(cmd, args, c, workspaceName)
	}
}

func (opts *applyCmdOpts) run(cmd *cobra.Command, args []string, c client.Client, workspaceName string) error {
	var planID string
	if len(args) > 0 {
		planID = args[0]
	}

	log.Info().
		Str("workspace", workspaceName).
		Str("planId", planID).
		Bool("destroy", opts.Destroy).
		Bool("autoApprove", opts.AutoApprove).
		Dur("lockTimeout", opts.LockTimeout).
		Bool("deleteWorkspace", opts.DeleteWorkspace).
		Bool("refreshStalePlan", opts.RefreshStalePlan).
		Msg("Apply requested")
	requireApproval := !opts.AutoApprove && planID == ""

	operation := tofu.OperationApply
	if opts.Destroy {
		operation = tofu.OperationDestroy
	}

	log.Debug().Msg("Ensuring a plan exists that can be approved")
	planID, err := ensurePlan(cmd, opts, c, workspaceName, planID)
	if err != nil {
		return err
	}
	if planID == "" {
		return opts.deleteWorkspaceIfRequested(cmd, c, workspaceName)
	}

	if requireApproval {
		log.Info().Str("workspace", workspaceName).Str("planId", planID).Msg("Waiting for interactive approval")
		if err := confirmApply(cmd, workspaceName, planID, operation); err != nil {
			return err
		}
	} else {
		log.Info().
			Str("workspace", workspaceName).
			Str("planId", planID).
			Bool("autoApprove", opts.AutoApprove).
			Msg("Skipping approval: saved plan supplied or automatic approval requested")
	}

	applyOptions := opts.workflowInput()
	if !opts.RefreshStalePlan {
		applyOptions.Snapshot = nil
	}

	result, err := updateStackWorkflow[workflows.ApplyResult](
		cmd,
		c,
		workspaceName,
		workflows.StackWorkflowApplyUpdate,
		&workflows.ApplyInput{
			CommonInput:      applyOptions,
			Destroy:          opts.Destroy,
			PlanID:           planID,
			RefreshStalePlan: opts.RefreshStalePlan,
		},
		renderStreamEvent(cmd.ErrOrStderr()),
	)

	uiResult := &tofu.UIResult{
		Operation: operation,
		PlanID:    planID,
	}
	if result != nil {
		uiResult.Events = result.Events
		uiResult.RefreshOnly = result.RefreshOnly
	}

	if err := opts.renderResult(cmd, uiResult, err); err != nil {
		return err
	}

	return opts.deleteWorkspaceIfRequested(cmd, c, workspaceName)
}

func (opts *applyCmdOpts) preRunE(cmd *cobra.Command, args []string) error {
	if opts.RefreshStalePlan && (len(args) != 1 || opts.Destroy) {
		return fmt.Errorf("--refresh-stale-plan requires apply <plan-id>")
	}

	return opts.commonOpts.preRunE(cmd, args)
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
		log.Warn().Str("workspace", workspaceName).Str("planId", planID).Msg("Approval input unavailable; apply will not be submitted")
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
		log.Info().Str("workspace", workspaceName).Str("planId", planID).Msg("Approval declined; apply will not be submitted")
		return gh.FatalError{
			Msg: "Operation cancelled.",
		}
	}

	log.Info().Str("workspace", workspaceName).Str("planId", planID).Msg("Plan approved")
	return nil
}

func ensurePlan(
	cmd *cobra.Command,
	opts *applyCmdOpts,
	c client.Client,
	workspaceName, planID string,
) (string, error) {
	if planID != "" {
		log.Info().Str("workspace", workspaceName).Str("planId", planID).Msg("Using supplied saved plan")
		return planID, nil
	}

	log.Debug().Msg("Plan does not exist - create a plan for approval")

	planned, planErr := createPlan(
		cmd,
		c,
		workspaceName,
		&workflows.PlanInput{
			CommonInput: opts.workflowInput(),
			Destroy:     opts.Destroy,
			Variables:   opts.Variables,
		},
		opts.Input,
	)

	preview := &tofu.UIResult{
		Operation: tofu.OperationPlan,
	}
	if planned != nil {
		preview.Events = planned.Events
		preview.Details = planned.Details
		preview.HasChanges = &planned.HasChanges

		if planned.HasChanges {
			preview.PlanID = planned.WorkflowID
		}
	}

	if planErr != nil {
		return "", opts.renderResult(cmd, preview, planErr)
	}

	if !planned.HasChanges {
		log.Info().Str("workspace", workspaceName).Msg("Plan has no changes; skipping approval and apply")
		preview.Operation = tofu.OperationApply
		if opts.Destroy {
			preview.Operation = tofu.OperationDestroy
		}

		// An empty ID with no error means there is nothing to apply.
		return "", opts.renderResult(cmd, preview, nil)
	}

	preview.Status = tofu.StatusSucceeded
	if err := renderUIResult(cmd, preview, cmd.ErrOrStderr(), tofu.OutputTable); err != nil {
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
	opts.addVariableFlags(cmd)

	cmd.Flags().BoolVar(
		&opts.AutoApprove, "auto-approve",
		viper.GetBool("auto_approve"), "Skip interactive approval of plan before applying",
	)

	cmd.Flags().BoolVar(
		&opts.RefreshStalePlan, "refresh-stale-plan",
		viper.GetBool("refresh_stale_plan"),
		"Replan the current checkout and apply only if the approved changes are equivalent",
	)

	return cmd
}
