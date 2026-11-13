/*
 * Copyright 2026 Toforal authors <https://github.com/toforal/toforal/graphs/contributors>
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

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/toforal/toforal/pkg/activities"
	"github.com/toforal/toforal/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/contrib/sysinfo"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

type runCmdOpts struct {
	temporal  *temporal.TemporalOpts
	TaskQueue string
}

func runCmd(opts *runCmdOpts) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		metrics, err := temporal.NewPrometheusHandler(
			opts.temporal.MetricsListenAddress,
			opts.temporal.MetricsPrefix,
			nil,
		)
		if err != nil {
			return fmt.Errorf("error creating prometheus handler: %w", err)
		}
		defer func() {
			if err := metrics.Close(); err != nil {
				log.Warn().Err(err).Msg("error closing prometheus handler")
			}
		}()

		c, err := temporal.NewConnection(
			append(
				temporal.ParseCobraOpts(opts.temporal),
				temporal.WithZerolog(&log.Logger),
				temporal.WithMetrics(metrics),
			)...,
		)
		if err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Unable to create client",
			}
		}
		defer c.Close()

		w := worker.New(c, opts.TaskQueue, worker.Options{
			SysInfoProvider: sysinfo.SysInfoProvider(),
		})

		log.Debug().Msg("Registering workflows")
		w.RegisterWorkflowWithOptions(workflows.StackWorkflow, workflow.RegisterOptions{
			Name: "stackWorkflow",
		})

		acts, err := activities.NewActivities()
		if err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Unable to create activities",
			}
		}

		log.Debug().Msg("Registering activities")
		w.RegisterActivity(acts)

		if err := temporal.NewHealthCheck(
			cmd.Context(),
			[]string{opts.TaskQueue},
			opts.temporal.HealthListenAddress,
			c,
		); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Error starting health check",
			}
		}

		log.Info().Msg("Starting worker")
		if err := w.Run(worker.InterruptCh()); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Workflow stopped",
			}
		}

		return nil
	}
}

func newRunCmd() *cobra.Command {
	var opts runCmdOpts

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run a Toforal project",
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if opts.TaskQueue == "" {
				return fmt.Errorf("task queue not set")
			}

			return nil
		},
		RunE: runCmd(&opts),
	}

	viper.SetDefault("task_queue", "toforal")
	cmd.Flags().StringVar(
		&opts.TaskQueue, "task-queue",
		viper.GetString("task_queue"), "Temporal task queue value",
	)

	opts.temporal = temporal.NewCobraOpts(cmd, &temporal.TemporalOpts{})

	return cmd
}
