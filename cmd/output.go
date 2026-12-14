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
	"encoding/json"
	"fmt"
	"slices"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
)

func newOutputCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		Output        string
		ShowSensitive bool
	}

	cmd := &cobra.Command{
		Use:   "output [name]",
		Short: "Show recorded workspace outputs",
		Args:  cobra.MaximumNArgs(1),
		PreRunE: func(_ *cobra.Command, _ []string) error {
			if !slices.Contains(tofu.OutputTypes, tofu.UIOutput(opts.Output)) {
				return fmt.Errorf("unsupported output format: %q", opts.Output)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runOutputCmd(cmd, temporalOpts, args, tofu.UIOutput(opts.Output), opts.ShowSensitive)
		},
	}

	viper.SetDefault("output", tofu.OutputTable)
	cmd.Flags().StringVarP(
		&opts.Output, "output", "o",
		viper.GetString("output"),
		fmt.Sprintf(
			"Output format: %s, %s, %s",
			tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML,
		),
	)

	cmd.Flags().BoolVar(
		&opts.ShowSensitive, "show-sensitive",
		viper.GetBool("show_sensitive"), "If specified, sensitive values will be displayed",
	)

	return cmd
}

func runOutputCmd(
	cmd *cobra.Command,
	temporalOpts *temporal.TemporalOpts,
	args []string,
	format tofu.UIOutput,
	showSensitive bool,
) error {
	workspaceName, err := getWorkspaceName()
	if err != nil {
		return err
	}

	var name string
	if len(args) > 0 {
		name = args[0]
	}

	l := log.With().
		Str("workspace", workspaceName).
		Str("outputName", name).
		Bool("showSensitive", showSensitive).
		Logger()

	c, err := tmprl.NewConnection(cmd, temporalOpts)
	if err != nil {
		return err
	}
	defer c.Close()

	l.Info().Msg("Reading recorded workspace outputs")

	response, err := c.QueryWorkflowWithOptions(
		cmd.Context(),
		&client.QueryWorkflowWithOptionsRequest{
			WorkflowID:           workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
			QueryType:            workflows.StackWorkflowReadStateQuery,
			QueryRejectCondition: enums.QUERY_REJECT_CONDITION_NOT_OPEN,
		},
	)
	if err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Unable to read outputs for workspace %q", workspaceName),
		}
	}

	if response.QueryRejected != nil {
		return gh.FatalError{
			Msg: fmt.Sprintf("Workspace %q is no longer running", workspaceName),
		}
	}

	var rawState []byte
	if err := response.QueryResult.Get(&rawState); err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   "Unable to decode workspace state",
		}
	}

	state := struct {
		Outputs tofu.Outputs `json:"outputs"`
	}{
		Outputs: tofu.Outputs{},
	}

	if len(rawState) > 0 {
		if err := json.Unmarshal(rawState, &state); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Unable to decode workspace outputs",
			}
		}
	}

	if state.Outputs == nil {
		state.Outputs = tofu.Outputs{}
	}

	if err := state.Outputs.Render(cmd.OutOrStdout(), format, name, showSensitive); err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   err.Error(),
		}
	}

	l.Info().Int("outputCount", len(state.Outputs)).Msg("Workspace outputs displayed")
	return nil
}
