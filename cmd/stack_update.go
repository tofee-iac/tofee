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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/contrib/workflowstreams"
	"go.temporal.io/sdk/converter"
)

// updateStackWorkflow connects to Temporal, sends an Update to the workspace's
// stack workflow (starting it if necessary) and waits for the Update result.
// The client is closed before returning.
func updateStackWorkflow[R any](
	cmd *cobra.Command,
	temporalOpts *temporal.TemporalOpts,
	workspaceName, updateName string,
	input any,
	onEvent func(tofu.StreamEvent) error,
) (*R, error) {
	logger := log.With().Str("workspace", workspaceName).
		Str("workflowId", workflows.GetWorkflowIDFromWorkspaceName(workspaceName)).
		Str("updateName", updateName).Logger()
	c, err := tmprl.NewConnection(cmd, temporalOpts)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	updateOptions := client.UpdateWorkflowOptions{
		Args:         []any{input},
		UpdateName:   updateName,
		WaitForStage: client.WorkflowUpdateStageAccepted,
	}

	startWorkflowOp := c.NewWithStartWorkflowOperation(
		workflows.StackStartWorkflowOptions(workspaceName),
		workflows.StackWorkflow,
		nil,
	)

	logger.Info().Msg("Submitting workspace operation; starting workspace if absent")
	handler, err := c.UpdateWithStartWorkflow(cmd.Context(), client.UpdateWithStartWorkflowOptions{
		StartWorkflowOperation: startWorkflowOp,
		UpdateOptions:          updateOptions,
	})
	if err != nil {
		logger.Error().Err(err).Msg("Workspace operation was not accepted")
		return nil, gh.FatalError{
			Cause: err,
			Msg:   "Unable to update workflow",
		}
	}

	logger = logger.With().Str("updateId", handler.UpdateID()).Logger()
	logger.Info().Msg("Workspace operation accepted; waiting for completion")
	stopStreaming := subscribeStackOutput(
		cmd.Context(),
		c,
		workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
		handler.UpdateID(),
		onEvent,
	)
	defer stopStreaming()

	var result *R
	if err := handler.Get(cmd.Context(), &result); err != nil {
		logger.Error().Err(err).Msg("Workspace operation failed while waiting for result")
		return nil, gh.FatalError{
			Cause: err,
			Msg:   "Unable to get update result",
		}
	}

	logger.Info().Msg("Workspace operation completed")
	return result, nil
}

func subscribeStackOutput(
	ctx context.Context,
	c client.Client,
	workspaceID, updateID string,
	onEvent func(tofu.StreamEvent) error,
) func() {
	logger := log.With().Str("workflowId", workspaceID).Str("updateId", updateID).Logger()
	streamCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)

	go func() {
		stream := workflowstreams.NewClient(
			c,
			workspaceID,
			workflowstreams.Options{},
		)

		defer func() {
			closeCtx, closeCancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)
			defer closeCancel()

			if err := stream.Close(closeCtx); err != nil {
				logger.Warn().Err(err).Msg("Error closing output stream")
			}
		}()

		for item, err := range stream.Subscribe(
			streamCtx,
			workflowstreams.SubscribeOptions{
				Topics:     []string{tofu.StreamTopic(updateID)},
				FromOffset: 0,
			},
		) {
			if err != nil {
				done <- err
				return
			}

			var event tofu.StreamEvent
			if err := converter.GetDefaultDataConverter().FromPayload(
				item.Data,
				&event,
			); err != nil {
				done <- err
				return
			}

			if event.End {
				done <- nil
				return
			}

			if onEvent != nil {
				if err := onEvent(event); err != nil {
					done <- err
					return
				}
			}
		}

		done <- nil
	}()

	return func() {
		defer cancel()

		drainCtx, drainCancel := context.WithTimeout(ctx, 5*time.Second)
		defer drainCancel()

		var err error

		select {
		case err = <-done:
			logger.Debug().Msg("Progress subscription finished")

		case <-drainCtx.Done():
			cancel()
			err = <-done

			if ctx.Err() == nil {
				logger.Warn().Msg("Timed out waiting for remaining progress output; operation result is unaffected")
			}
		}

		if err != nil && !errors.Is(err, context.Canceled) {
			logger.Warn().Err(err).Msg("Error receiving command output; operation result is unaffected")
		}
	}
}

func renderStreamEvent(out io.Writer) func(tofu.StreamEvent) error {
	return func(event tofu.StreamEvent) error {
		message := event.Text

		if len(event.Event) > 0 {
			var uiEvent tofu.UIEvent
			if err := json.Unmarshal(event.Event, &uiEvent); err != nil {
				return fmt.Errorf("decode streamed event: %w", err)
			}

			message = uiEvent.Message
		}

		if strings.TrimSpace(message) == "" {
			return nil
		}

		_, err := fmt.Fprintf(
			out,
			"[%s attempt %d] %s\n",
			event.Stage,
			event.Attempt,
			message,
		)
		return err
	}
}
