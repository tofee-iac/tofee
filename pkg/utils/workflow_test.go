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
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

func TestWorkflowUUID(t *testing.T) {
	for _, count := range []int{1, 2} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			env.ExecuteWorkflow(func(ctx workflow.Context) ([]string, error) {
				var result []string
				for range count {
					value, err := UUID(ctx)
					if err != nil {
						return nil, err
					}
					result = append(result, value.String())
				}
				return result, nil
			})
			require.NoError(t, env.GetWorkflowError())
			var values []string
			require.NoError(t, env.GetWorkflowResult(&values))
			require.Len(t, values, count)
			for _, value := range values {
				assert.NotEmpty(t, value)
			}
			if count == 2 {
				assert.NotEqual(t, values[0], values[1])
			}
		})
	}
}
