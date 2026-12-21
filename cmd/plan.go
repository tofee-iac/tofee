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
	"os"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

type planCmdOpts struct {
	commonOpts

	Destroy     bool
	RefreshOnly bool
	Replace     []string
}

func createPlan(
	cmd *cobra.Command,
	c client.Client,
	workspaceName string,
	input *workflows.PlanInput,
	allowInput bool,
) (*workflows.PlanResult, error) {
	prompted := make(map[string]bool)

	for {
		result, err := requestPlan(cmd, c, workspaceName, input)
		if err == nil {
			return result, nil
		}
		if cmd.Context().Err() != nil {
			return nil, err
		}

		events, decodeErr := tofee.OperationFailureEvents(err)
		if decodeErr != nil {
			log.Warn().Err(decodeErr).Msg("Unable to read missing-variable diagnostics")
			return nil, err
		}

		names := events.MissingVariables()
		if len(names) == 0 || !allowInput {
			return nil, err
		}

		stdin, ok := cmd.InOrStdin().(*os.File)
		if !ok || !terminalOutput(stdin) || !terminalOutput(cmd.ErrOrStderr()) {
			log.Debug().Strs("variables", names).
				Msg("Required variables are missing; interactive input is unavailable")
			return nil, err
		}

		for _, name := range names {
			// Avoid repeatedly asking if an answer didn't resolve the error.
			if prompted[name] {
				return nil, err
			}
		}

		for _, name := range names {
			answer, promptErr := promptVariable(cmd, stdin, events.VariablePrompt(name))
			if promptErr != nil {
				return nil, promptErr
			}

			input.Variables = append(input.Variables, tofu.VariableInput{
				Value: name + "=" + answer,
			})
			prompted[name] = true
		}

		log.Info().Strs("variables", names).
			Msg("Required variable values supplied; requesting a new plan")
	}
}

func requestPlan(
	cmd *cobra.Command,
	c client.Client,
	workspaceName string,
	input *workflows.PlanInput,
) (*workflows.PlanResult, error) {
	input.VariableEnvironment = tofu.ReadVariableEnvironment(os.Environ())

	log.Info().
		Str("workspace", workspaceName).
		Int("snapshotBytes", len(input.Snapshot)).
		Bool("destroy", input.Destroy).
		Bool("refreshOnly", input.RefreshOnly).
		Dur("lockTimeout", input.LockTimeout).
		Dur("timeout", input.GetTimeout()).
		Int32("maxAttempts", input.RetryPolicy().MaximumAttempts).
		Int("replaceCount", len(input.Replace)).
		Int("variableInputCount", len(input.Variables)).
		Int("environmentVariableCount", len(input.VariableEnvironment)).
		Msg("Requesting plan")

	result, err := updateStackWorkflow[workflows.PlanResult](
		cmd,
		c,
		workspaceName,
		workflows.StackWorkflowPlanUpdate,
		input,
		renderStreamEvent(cmd.ErrOrStderr()),
	)
	if err != nil {
		return nil, err
	}

	if result == nil || (result.HasChanges && result.WorkflowID == "") {
		return nil, gh.FatalError{
			Msg: "Planning completed without returning a plan ID",
		}
	}

	log.Info().Str("workspace", workspaceName).Str("planId", result.WorkflowID).Bool("hasChanges", result.HasChanges).Msg("Plan ready")
	return result, nil
}

func planCmd(opts *planCmdOpts, temporalOpts *temporal.TemporalOpts) func(cmd *cobra.Command, args []string) error {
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

		result, err := createPlan(cmd, c, workspaceName, &workflows.PlanInput{
			CommonInput: opts.workflowInput(),
			Destroy:     opts.Destroy,
			Replace:     opts.Replace,
			RefreshOnly: opts.RefreshOnly,
			Variables:   opts.Variables,
		}, opts.Input)
		uiResult := &tofu.UIResult{
			Operation:   tofu.OperationPlan,
			RefreshOnly: opts.RefreshOnly,
		}
		if result != nil {
			uiResult.Events = result.Events
			uiResult.Details = result.Details
			uiResult.HasChanges = &result.HasChanges

			if result.HasChanges {
				uiResult.PlanID = result.WorkflowID
			}
		}

		return opts.renderResult(cmd, uiResult, err)
	}
}

func newPlanCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts planCmdOpts

	cmd := &cobra.Command{
		Use:     "plan",
		Short:   "Generate an execution plan",
		Args:    cobra.NoArgs,
		PreRunE: opts.preRunE,
		RunE:    planCmd(&opts, temporalOpts),
	}

	cmd.AddCommand(
		newPlanExportCmd(temporalOpts),
		newPlanListCmd(temporalOpts),
	)

	opts.addFlags(cmd)
	opts.addVariableFlags(cmd)

	cmd.Flags().BoolVar(
		&opts.Destroy, "destroy",
		viper.GetBool("destroy"), "Create a destroy plan using the workspace's stored configuration snapshot; --file-path is ignored",
	)

	cmd.Flags().StringArrayVar(
		&opts.Replace, "replace",
		viper.GetStringSlice("replace"), "Force replacement of a resource instance; may be specified multiple times",
	)

	cmd.Flags().BoolVar(
		&opts.RefreshOnly, "refresh-only",
		viper.GetBool("refresh_only"), "Plan state and output updates using the workspace snapshot; --file-path is ignored",
	)

	cmd.MarkFlagsMutuallyExclusive("replace", "destroy", "refresh-only")

	return cmd
}
