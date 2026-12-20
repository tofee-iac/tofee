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

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
)

func newDriftConfigureCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var policy workflows.DriftPolicy

	cmd := &cobra.Command{
		Use:   "configure",
		Short: "Configure scheduled drift detection for the selected workspace",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := configureDriftPolicy(cmd, temporalOpts, &policy); err != nil {
				return err
			}

			_, err := fmt.Fprintln(cmd.OutOrStdout(), "Drift detection configured.")
			return err
		},
	}

	viper.SetDefault("drift_mode", string(workflows.DriftModeNotify))
	cmd.Flags().StringVar(
		&policy.Mode, "mode",
		viper.GetString("drift_mode"), "Resolution mode: notify or apply",
	)

	viper.SetDefault("drift_jitter", "0s")
	cmd.Flags().DurationVar(
		&policy.Jitter, "jitter",
		viper.GetDuration("drift_jitter"), "Maximum random delay after each scheduled time, for example 30s or 5m",
	)

	viper.SetDefault("drift_schedule", "0 * * * *") // Check every hour
	cmd.Flags().StringVar(
		&policy.Schedule, "schedule",
		viper.GetString("drift_schedule"), "Cron schedule, evaluated in UTC",
	)

	cmd.Flags().StringArrayVar(
		&policy.NotifyTargets, "notify-target",
		viper.GetStringSlice("drift_notify_targets"), "Notification Activity name; may be repeated",
	)

	viper.SetDefault("drift_heartbeat_timeout", workflows.DefaultHeartbeatTimeout)
	cmd.Flags().DurationVar(
		&policy.HeartbeatTimeout, "heartbeat-timeout",
		viper.GetDuration("drift_heartbeat_timeout"),
		"Maximum time without an Activity heartbeat; zero uses the default",
	)

	viper.SetDefault("drift_timeout", workflows.DefaultActivityTimeout)
	cmd.Flags().DurationVar(
		&policy.Timeout, "timeout",
		viper.GetDuration("drift_timeout"), "Maximum duration of each execution attempt",
	)

	return cmd
}
