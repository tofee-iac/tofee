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
	"errors"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
	temporalSDK "go.temporal.io/sdk/temporal"
)

func newDriftCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "drift",
		Short: "Configure scheduled drift detection",
	}

	cmd.AddCommand(
		newDriftConfigureCmd(temporalOpts),
		newDriftShowCmd(temporalOpts),
		newDriftDisableCmd(temporalOpts),
	)

	return cmd
}

func configureDriftPolicy(cmd *cobra.Command, temporalOpts *temporal.TemporalOpts, policy *workflows.DriftPolicy) error {
	workspaceName, err := getWorkspaceName()
	if err != nil {
		return err
	}

	if policy != nil {
		policy.WorkspaceName = workspaceName
		if err := policy.Validate(); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   err.Error(),
			}
		}
	}

	logger := log.With().Str("workspace", workspaceName).Bool("enabled", policy != nil).Logger()
	if policy != nil {
		logger.Info().
			Str("mode", policy.Mode).
			Str("schedule", policy.Schedule).
			Dur("jitter", policy.Jitter).
			Strs("notifyTargets", policy.NotifyTargets).
			Msg("Configuring drift detection")
	} else {
		logger.Info().Msg("Disabling drift detection")
	}
	c, err := tmprl.NewConnection(cmd, temporalOpts)
	if err != nil {
		return err
	}
	defer c.Close()

	handle, err := c.UpdateWorkflow(cmd.Context(), client.UpdateWorkflowOptions{
		WorkflowID:   workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
		UpdateName:   workflows.StackWorkflowConfigureDriftUpdate,
		WaitForStage: client.WorkflowUpdateStageCompleted,
		Args: []any{
			policy,
		},
	})
	if err != nil {
		return driftCommandError("Unable to update drift policy", err)
	}

	logger.Debug().Str("updateId", handle.UpdateID()).Msg("Drift policy update submitted")
	if err := handle.Get(cmd.Context(), nil); err != nil {
		return driftCommandError("Unable to update drift policy", err)
	}

	logger.Info().Msg("Drift policy update completed")
	return nil
}

func driftCommandError(message string, err error) error {
	if appErr, ok := errors.AsType[*temporalSDK.ApplicationError](err); ok {
		message = appErr.Message()
	}

	return gh.FatalError{
		Cause: err,
		Msg:   message,
	}
}
