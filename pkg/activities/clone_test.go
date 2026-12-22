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
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
)

func TestCloneRestoresSnapshot(t *testing.T) {
	for _, tt := range []struct {
		name string
		lock []byte
	}{
		{name: "snapshot lock"}, {name: "explicit dependency lock", lock: []byte("replacement lock")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			source := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(source, "main.tf"), []byte("configuration"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(source, tofu.DependencyLockFile), []byte("original lock"), 0o600))
			require.NoError(t, tofee.WriteOverrideFiles(source))
			snapshot, err := tofee.CreateSnapshot(t.Context(), source)
			require.NoError(t, err)
			instance, err := NewActivities("http://backend", t.TempDir())
			require.NoError(t, err)
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestActivityEnvironment()
			env.RegisterActivity(instance.Clone)
			result, err := env.ExecuteActivity(instance.Clone, &CloneInput{Snapshot: snapshot, DependencyLock: tt.lock})
			require.NoError(t, err)
			var clone CloneResult
			require.NoError(t, result.Get(&clone))
			defer func() { assert.NoError(t, os.RemoveAll(clone.Dir)) }()
			contents, err := os.ReadFile(filepath.Join(clone.Dir, "main.tf"))
			require.NoError(t, err)
			assert.Equal(t, "configuration", string(contents))
			wantLock := "original lock"
			if tt.lock != nil {
				wantLock = string(tt.lock)
			}
			contents, err = os.ReadFile(filepath.Join(clone.Dir, tofu.DependencyLockFile))
			require.NoError(t, err)
			assert.Equal(t, wantLock, string(contents))
			matches, err := filepath.Glob(filepath.Join(clone.Dir, "*tofee_override.tf"))
			require.NoError(t, err)
			assert.Len(t, matches, 1)
			assert.NoDirExists(t, filepath.Join(clone.Dir, tofu.DataDirectory))
		})
	}
}

func TestCloneRejectsMissingSnapshot(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input *CloneInput
	}{
		{name: "nil"}, {name: "empty", input: &CloneInput{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestActivityEnvironment()
			env.RegisterActivity((&Activities{}).Clone)
			_, err := env.ExecuteActivity((&Activities{}).Clone, tt.input)
			var appErr *temporal.ApplicationError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, tofee.TypeSnapshotUnavailable, appErr.Type())
			assert.True(t, appErr.NonRetryable())
		})
	}
}
