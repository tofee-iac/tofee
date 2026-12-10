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
	"path/filepath"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

func newDriftConfigureCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var mode string
	var policy workflows.DriftPolicy

	cmd := &cobra.Command{
		Use:   "configure",
		Short: "Create or replace the workspace drift policy",
		Args:  cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			policy.Mode = workflows.DriftMode(mode)

			path, err := filepath.Abs(policy.FilePath)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to resolve configuration path",
				}
			}
			policy.FilePath = path

			if err := policy.Validate(); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   err.Error(),
				}
			}

			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := configureDriftPolicy(cmd, temporalOpts, &policy); err != nil {
				return err
			}

			_, err := fmt.Fprintln(cmd.OutOrStdout(), "Drift policy configured.")

			return err
		},
	}

	cmd.Flags().StringArrayVar(
		&policy.AlertDestinations, "alert",
		viper.GetStringSlice("alert"), "Alert destination reference; may be repeated",
	)

	viper.SetDefault("mode", string(workflows.DriftModeAlert))
	cmd.Flags().StringVar(
		&mode, "mode",
		viper.GetString("mode"), "Drift policy mode: alert or fix",
	)

	viper.SetDefault("file_path", ".")
	cmd.Flags().StringVarP(
		&policy.FilePath, "file-path", "f",
		viper.GetString("file_path"), "Path to the configuration to check",
	)

	viper.SetDefault("schedule", "0 * * * *") // Default to once per hour
	cmd.Flags().StringVar(
		&policy.Schedule, "schedule",
		viper.GetString("schedule"), "Cron schedule, evaluated in UTC",
	)

	return cmd
}

func configureDriftPolicy(cmd *cobra.Command, temporalOpts *temporal.TemporalOpts, policy *workflows.DriftPolicy) error {
	workspaceName, err := getWorkspaceName()
	if err != nil {
		return err
	}

	workflowID := workflows.GetWorkflowIDFromWorkspaceName(workspaceName)

	c, err := tmprl.NewConnection(cmd, temporalOpts)
	if err != nil {
		return err
	}
	defer c.Close()

	handle, err := c.UpdateWorkflow(cmd.Context(), client.UpdateWorkflowOptions{
		WorkflowID:   workflowID,
		UpdateName:   workflows.StackWorkflowConfigureDriftUpdate,
		WaitForStage: client.WorkflowUpdateStageCompleted,
		Args:         []any{policy},
	})
	if err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   "Unable to update drift policy",
		}
	}

	if err := handle.Get(cmd.Context(), nil); err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   "Unable to update drift policy",
		}
	}

	return nil
}
