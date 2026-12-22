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

package activities

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/contrib/workflowstreams"
	"go.temporal.io/sdk/mocks"
	"go.temporal.io/sdk/temporal"
)

func TestInitActivityDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		name   string
		failed bool
	}{{name: "success"}, {name: "configuration error", failed: true}} {
		t.Run(tt.name, func(t *testing.T) {
			output := `{"type":"change_summary"}`
			code := "0"
			if tt.failed {
				output = `{"type":"diagnostic","diagnostic":{"severity":"error","summary":"Invalid resource type"}}`
				code = "1"
			}
			instance := activityCommandFixture(t, output, code)
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, tofu.DependencyLockFile), []byte("lock selections"), 0o600))
			c := mocks.NewClient(t)
			c.On("SignalWorkflow", mock.Anything, testActivityWorkspaceID, "", workflowstreams.PublishSignalName,
				mock.Anything).Return(nil).Maybe()
			env := activityEnvironment(c, 1)
			env.RegisterActivity(instance.Init)
			_, err := env.ExecuteActivity(instance.Init, &InitInput{WorkflowID: testActivityWorkspaceID, Dir: dir, OperationID: "operation"})
			if tt.failed {
				var failure *temporal.ApplicationError
				require.ErrorAs(t, err, &failure)
				assert.True(t, failure.NonRetryable())
				events, decodeErr := tofee.OperationFailureEvents(err)
				require.NoError(t, decodeErr)
				require.Len(t, events.ErrorDiagnostics(), 1)
				assert.Equal(t, "Invalid resource type", events.ErrorDiagnostics()[0].Summary)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
