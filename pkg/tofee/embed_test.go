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

package tofee

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteOverrideFiles(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		files   map[string]string
		removed []string
	}{
		{name: "empty directory"},
		{
			name: "legacy generated override", files: map[string]string{"old_tofee_override.tf": string(tofeeOverride)},
			removed: []string{"old_tofee_override.tf"},
		},
		{name: "user override and late filename", files: map[string]string{
			"user_tofee_override.tf": "# user maintained", "zzzz.tf": "# configuration",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, content := range tt.files {
				writeTestFile(t, dir, name, content)
			}
			for range 3 {
				require.NoError(t, WriteOverrideFiles(dir))
				for _, name := range tt.removed {
					assert.NoFileExists(t, filepath.Join(dir, name))
				}
				count := 0
				for name, content := range snapshotFiles(t, dir) {
					if strings.HasPrefix(content, overrideMarker) {
						count++
						assert.True(t, strings.HasSuffix(name, "tofee_override.tf"))
						assert.Equal(t, overrideMarker+string(tofeeOverride), content)
						if _, exists := tt.files["zzzz.tf"]; exists {
							assert.Greater(t, name, "zzzz.tf")
						}
					} else {
						assert.Equal(t, tt.files[name], content)
					}
				}
				assert.Equal(t, 1, count)
			}
			if content, exists := tt.files["user_tofee_override.tf"]; exists {
				assert.Equal(t, content, snapshotFiles(t, dir)["user_tofee_override.tf"])
			}
		})
	}
}
