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
	"context"
	"fmt"
	"os"
	"time"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/state"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/contrib/sysinfo"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

type workerCmdOpts struct {
	BackendPort          int
	DeploymentName       string
	SkipSearchAttributes bool
	TmpDir               string
}

func getDeploymentOptions(enabled bool, opts *workerCmdOpts) worker.DeploymentOptions {
	o := worker.DeploymentOptions{
		UseVersioning: enabled,
	}

	if enabled {
		o.DefaultVersioningBehavior = workflow.VersioningBehaviorPinned
		o.Version = worker.WorkerDeploymentVersion{
			DeploymentName: opts.DeploymentName,
			BuildID:        GitCommit,
		}
	}

	return o
}

func workerCmd(opts *workerCmdOpts, temporalOpts *temporal.TemporalOpts) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		metrics, err := temporal.NewPrometheusHandler(
			temporalOpts.MetricsListenAddress,
			temporalOpts.MetricsPrefix,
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

		c, err := tmprl.NewConnection(cmd, temporalOpts, temporal.WithMetrics(metrics))
		if err != nil {
			return err
		}
		defer c.Close()

		if !opts.SkipSearchAttributes {
			if err := prepareWorker(cmd.Context(), c, temporalOpts); err != nil {
				return err
			}
		} else {
			log.Warn().Str("namespace", temporalOpts.Namespace).
				Msg("Search attribute preparation skipped; the required definitions must already exist with the correct types")
		}

		backend, err := state.NewStateBackend(cmd.Context(), c, opts.BackendPort)
		if err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Error starting the backend server",
			}
		}
		log.Info().Str("address", backend.Address).Msg("State backend HTTP server running")

		defer func() {
			log.Debug().Msg("Closing state backend")
			ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Second)
			defer cancel()

			if err := backend.Shutdown(ctx); err != nil {
				log.Error().Err(err).Msg("Error stopping state backend")
			}
		}()

		enableVersioning := GitCommit != ""
		log.Info().Str("deploymentName", opts.DeploymentName).Str("buildId", GitCommit).Bool("versioned", enableVersioning).Msg("Starting worker")
		w := worker.New(c, workflows.TaskQueue, worker.Options{
			SysInfoProvider:   sysinfo.SysInfoProvider(),
			DeploymentOptions: getDeploymentOptions(enableVersioning, opts),
			OnFatalError: func(err error) {
				log.Error().Err(err).Msg("Error connecting to Temporal server")
			},
		})

		if err := registerTemporalDependencies(w, backend, opts); err != nil {
			return err
		}

		if err := temporal.NewHealthCheck(
			cmd.Context(),
			[]string{workflows.TaskQueue},
			temporalOpts.HealthListenAddress,
			c,
		); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Error starting health check",
			}
		}

		tfEnvvars := tofu.ReadVariableEnvironmentKeys(os.Environ())
		if l := len(tfEnvvars); l > 0 {
			log.Warn().
				Strs("keys", tfEnvvars).
				Int("count", l).
				Msg("Worker TF_VAR_* values detected. These values may be recorded in plan/workspace data and exports, " +
					"and reused by future drift checks. Prefer runtime credential mechanisms where available.")
		}

		log.Info().
			Str("taskQueue", workflows.TaskQueue).
			Str("namespace", temporalOpts.Namespace).
			Str("tmpDir", opts.TmpDir).
			Msg("Starting worker")
		if err := w.Run(worker.InterruptCh()); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Workflow stopped",
			}
		}

		log.Info().Msg("Worker stopped")
		return nil
	}
}

func prepareWorker(ctx context.Context, c client.Client, temporalOpts *temporal.TemporalOpts) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	logger := log.With().Str("namespace", temporalOpts.Namespace).Logger()
	logger.Info().Msg("Ensuring search attributes exist")
	if err := tofee.EnsureSearchAttributes(ctx, c, temporalOpts.Namespace, temporalOpts.APIKey); err != nil {
		logger.Error().Err(err).Msg("Worker preparation failed")
		return gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Worker preparation failed for namespace %q: %v", temporalOpts.Namespace, err),
		}
	}
	logger.Info().Msg("Worker preparation completed")
	return nil
}

func newWorkerCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts workerCmdOpts

	cmd := &cobra.Command{
		Use:   "worker",
		Short: "Run the Temporal Worker",
		Args:  cobra.NoArgs,
		RunE:  workerCmd(&opts, temporalOpts),
	}

	viper.SetDefault("backend_port", 0)
	cmd.Flags().IntVarP(
		&opts.BackendPort, "backend-port", "p",
		viper.GetInt("backend_port"), "Port to use for the backend state server. Use 0 to randomly assign a free port.",
	)

	viper.SetDefault("deployment_name", "tofee")
	cmd.Flags().StringVar(
		&opts.DeploymentName, "deployment-name",
		viper.GetString("deployment_name"), "Name of the deployment. Used for Temporal versioning purposes.",
	)

	cmd.Flags().BoolVar(
		&opts.SkipSearchAttributes, "skip-search-attributes",
		viper.GetBool("skip_search_attributes"), "Skip check and provisioning of search attributes at runtime",
	)

	viper.SetDefault("tmp_dir", os.TempDir())
	cmd.Flags().StringVarP(
		&opts.TmpDir, "tmp-dir", "d",
		viper.GetString("tmp_dir"), "Location of temporary directory to store cloned data. This should be a shared volume across all Workers.",
	)

	return cmd
}

func registerTemporalDependencies(w worker.Worker, backend *state.StateBackend, opts *workerCmdOpts) error {
	log.Debug().Msg("Registering workflows")
	w.RegisterWorkflowWithOptions(workflows.DriftWorkflow, workflow.RegisterOptions{
		Name: workflows.WorkflowNameDrift,
	})
	w.RegisterWorkflowWithOptions(workflows.PlanWorkflow, workflow.RegisterOptions{
		Name: workflows.WorkflowNamePlan,
	})
	w.RegisterWorkflowWithOptions(workflows.StackWorkflow, workflow.RegisterOptions{
		Name: workflows.WorkflowNameStack,
	})

	acts, err := activities.NewActivities(backend.Address, opts.TmpDir)
	if err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   "Unable to create activities",
		}
	}

	log.Debug().Msg("Registering activities")
	w.RegisterActivity(acts)

	log.Debug().Msg("Registering notifcation activities")
	w.RegisterActivityWithOptions(activities.NotifyNoop, activity.RegisterOptions{
		Name: activities.NotifyActivityNoop.String(),
	})

	return nil
}
