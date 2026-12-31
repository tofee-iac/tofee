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

func TestPlanActivityArtifacts(t *testing.T) {
	for _, tt := range []struct {
		name, exit                                          string
		changed, badConfiguration, missingLock, invalidLock bool
	}{
		{name: "no changes", exit: "0"},
		{name: "changed plan", exit: "2", changed: true},
		{name: "invalid configuration", exit: "1", badConfiguration: true},
		{name: "no changes without providers", exit: "0", missingLock: true},
		{name: "changed plan without providers", exit: "2", changed: true, missingLock: true},
		{name: "unreadable dependency lock", exit: "0", invalidLock: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			output := `{"type":"change_summary"}`
			if tt.badConfiguration {
				output = `{"type":"diagnostic","diagnostic":{"severity":"error","summary":"Invalid resource type"}}`
			}
			instance := activityCommandFixture(t, output, tt.exit)
			dir := t.TempDir()
			if tt.invalidLock {
				require.NoError(t, os.Mkdir(filepath.Join(dir, tofu.DependencyLockFile), 0o700))
			} else if !tt.missingLock {
				require.NoError(t, os.WriteFile(filepath.Join(dir, tofu.DependencyLockFile), []byte("locked provider versions"), 0o600))
			}
			c := mocks.NewClient(t)
			c.On("SignalWorkflow", mock.Anything, testActivityWorkspaceID, "", workflowstreams.PublishSignalName, mock.Anything).Return(nil).Maybe()
			env := activityEnvironment(c, 1)
			env.RegisterActivity(instance.Plan)
			encoded, err := env.ExecuteActivity(instance.Plan, &PlanInput{WorkflowID: testActivityWorkspaceID, Dir: dir, OperationID: "operation"})
			if tt.badConfiguration {
				var failure *temporal.ApplicationError
				require.ErrorAs(t, err, &failure)
				assert.True(t, failure.NonRetryable())
				assert.Equal(t, tofee.TypePlanFailed, failure.Type())
				events, decodeErr := tofee.OperationFailureEvents(err)
				require.NoError(t, decodeErr)
				assert.Len(t, events.ErrorDiagnostics(), 1)
			} else if tt.invalidLock {
				assert.ErrorContains(t, err, "dependency lock file")
			} else {
				require.NoError(t, err)
				var result PlanResult
				require.NoError(t, encoded.Get(&result))
				assert.Equal(t, tt.changed, result.HasChanges)
				assert.Equal(t, []byte("binary plan"), result.Plan)
				if tt.missingLock {
					assert.Empty(t, result.DependencyLock)
				} else {
					assert.Equal(t, []byte("locked provider versions"), result.DependencyLock)
				}
				assert.JSONEq(t, `{"format_version":"1.0","resource_changes":[]}`, string(result.Details))
			}
		})
	}
}
