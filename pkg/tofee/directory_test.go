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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceSelection(t *testing.T) {
	for _, tt := range []struct {
		name     string
		contents *string
		want     string
		invalid  bool
	}{
		{name: "missing selection", want: DefaultWorkspaceName},
		{name: "stored selection", contents: new("staging"), want: "staging"},
		{name: "trimmed selection", contents: new(" \tproduction\r\n"), want: "production"},
		{name: "empty file", contents: new(" \n"), invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			previous := dataDir
			t.Cleanup(func() { dataDir = previous })
			dir := filepath.Join(t.TempDir(), "data")
			require.NoError(t, SetTofeePath(dir))
			require.NoError(t, EnsureTofeeDir())
			if tt.contents != nil {
				require.NoError(t, os.WriteFile(filepath.Join(dir, WorkspaceFileName), []byte(*tt.contents), 0o600))
			}
			got, err := GetWorkspaceName()
			if tt.invalid {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
			require.NoError(t, SetWorkspaceName("selected"))
			got, err = GetWorkspaceName()
			assert.NoError(t, err)
			assert.Equal(t, "selected", got)
			for range 2 {
				assert.NoError(t, ClearWorkspaceName())
			}
			got, err = GetWorkspaceName()
			assert.NoError(t, err)
			assert.Equal(t, DefaultWorkspaceName, got)
		})
	}
}
