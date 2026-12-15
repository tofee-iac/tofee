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
	"slices"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofu"
	temporal "github.com/zigflow/helpers"
)

func newShowCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		Output        string
		ShowSensitive bool
	}

	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show recorded workspace resources and outputs",
		Args:  cobra.NoArgs,
		PreRunE: func(_ *cobra.Command, _ []string) error {
			if !slices.Contains(tofu.OutputTypes, tofu.UIOutput(opts.Output)) {
				return fmt.Errorf("unsupported output format: %q", opts.Output)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			workspaceName, err := getWorkspaceName()
			if err != nil {
				return err
			}

			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			logger := log.With().
				Str("workspace", workspaceName).
				Str("format", opts.Output).
				Bool("showSensitive", opts.ShowSensitive).
				Logger()
			logger.Info().Msg("Reading recorded workspace state")

			rawState, err := readWorkspaceState(cmd, c, workspaceName)
			if err != nil {
				return err
			}

			if err := tofu.RenderState(
				cmd.OutOrStdout(),
				rawState,
				tofu.UIOutput(opts.Output),
				opts.ShowSensitive,
			); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   fmt.Sprintf("Unable to display workspace state: %s", err),
				}
			}

			logger.Info().Msg("Workspace state displayed")
			return nil
		},
	}

	viper.SetDefault("output", tofu.OutputTable)
	cmd.Flags().StringVarP(
		&opts.Output, "output", "o",
		viper.GetString("output"), "Output format: table, json or yaml",
	)

	cmd.Flags().BoolVar(
		&opts.ShowSensitive, "show-sensitive",
		viper.GetBool("show_sensitive"), "Show sensitive output values in table format",
	)

	return cmd
}
