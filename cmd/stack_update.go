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

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/tofee-iac/tofee/pkg/tofeeerrors"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

// updateStackWorkflow connects to Temporal, sends an Update to the workspace's
// stack workflow (starting it if necessary) and waits for the Update result.
// The client is closed before returning.
func updateStackWorkflow[R any](
	ctx context.Context,
	temporalOpts *temporal.TemporalOpts,
	workspaceName, updateName string,
	input any,
) (*R, error) {
	c, err := temporal.NewConnection(
		append(
			temporal.ParseCobraOpts(temporalOpts),
			temporal.WithZerolog(&log.Logger),
		)...,
	)
	if err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   tofeeerrors.ErrUnableToCreateClient,
		}
	}
	defer c.Close()

	log.Info().Msg("Doing a thing")
	fmt.Println(2222)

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

	handler, err := c.UpdateWithStartWorkflow(ctx, client.UpdateWithStartWorkflowOptions{
		StartWorkflowOperation: startWorkflowOp,
		UpdateOptions:          updateOptions,
	})
	if err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   "Unable to update workflow",
		}
	}

	var result *R
	if err := handler.Get(ctx, &result); err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   "Unable to get update result",
		}
	}

	return result, nil
}
