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

package utils

import (
	"time"

	"go.temporal.io/sdk/contrib/workflowstreams"
	"go.temporal.io/sdk/workflow"
)

const defaultPublisherTTL = 15 * time.Minute

// NewStreamContinueAsNewErrorWithOptions this is a copy of the method in workflowstreams, but accepting ContinueAsNewErrorOptions
func NewStreamContinueAsNewErrorWithOptions(
	ctx workflow.Context,
	stream *workflowstreams.WorkflowStream,
	wfn any,
	opts workflow.ContinueAsNewErrorOptions,
	buildArgs func(state *workflowstreams.WorkflowStreamState) []any,
) error {
	stream.DetachPollers()
	if err := workflow.Await(ctx, func() bool { return workflow.AllHandlersFinished(ctx) }); err != nil {
		return err
	}
	state, err := stream.GetState(defaultPublisherTTL)
	if err != nil {
		return err
	}
	return workflow.NewContinueAsNewErrorWithOptions(
		ctx,
		opts,
		wfn,
		buildArgs(state)...,
	)
}
