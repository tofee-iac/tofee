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
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/contrib/workflowstreams"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

func TestStreamContinueAsNew(t *testing.T) {
	for _, behavior := range []workflow.ContinueAsNewVersioningBehavior{
		workflow.ContinueAsNewVersioningBehaviorAutoUpgrade, workflow.ContinueAsNewVersioningBehaviorUnspecified,
	} {
		t.Run(fmt.Sprint(behavior), func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			env.ExecuteWorkflow(func(ctx workflow.Context) error {
				stream, err := workflowstreams.NewWorkflowStream(ctx, nil)
				if err != nil {
					return err
				}
				return NewStreamContinueAsNewErrorWithOptions(ctx, stream, "next-workflow",
					workflow.ContinueAsNewErrorOptions{InitialVersioningBehavior: behavior},
					func(state *workflowstreams.WorkflowStreamState) []any { return []any{"retained input", state} })
			})
			var next *workflow.ContinueAsNewError
			require.ErrorAs(t, env.GetWorkflowError(), &next)
			assert.Equal(t, behavior, next.InitialVersioningBehavior)
			var input string
			var streamState workflowstreams.WorkflowStreamState
			require.NoError(t, converter.GetDefaultDataConverter().FromPayloads(next.Input, &input, &streamState))
			assert.Equal(t, "retained input", input)
		})
	}
}
