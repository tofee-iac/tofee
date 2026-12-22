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
)

func TestSnapshotActivity(t *testing.T) {
	for _, tt := range []struct {
		name    string
		missing bool
	}{{name: "capture directory"}, {name: "missing directory", missing: true}} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "main.tf"), []byte("source"), 0o600))
			if tt.missing {
				dir = filepath.Join(dir, "missing")
			}
			env := activityEnvironment(nil, 1)
			instance := &Activities{}
			env.RegisterActivity(instance.Snapshot)
			value, err := env.ExecuteActivity(instance.Snapshot, &SnapshotInput{Dir: dir})
			if tt.missing {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			var data []byte
			require.NoError(t, value.Get(&data))
			restored := t.TempDir()
			require.NoError(t, tofee.RestoreSnapshot(t.Context(), restored, data))
			contents, err := os.ReadFile(filepath.Join(restored, "main.tf"))
			require.NoError(t, err)
			assert.Equal(t, "source", string(contents))
		})
	}
}
