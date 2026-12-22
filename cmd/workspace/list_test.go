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

package workspace

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

func TestWorkspaceListOutput(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, format string
		items        workspaceList
	}{
		{"human", OutputList, workspaceList{{Name: "default"}, {Name: testSelectedWorkspace, Active: true}}},
		{"empty", OutputList, workspaceList{}},
		{"JSON", OutputJSON, workspaceList{{Name: testSelectedWorkspace, Active: true}}},
		{"YAML", OutputYAML, workspaceList{{Name: testSelectedWorkspace, Active: true}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var output bytes.Buffer
			require.NoError(t, tt.items.Render(&output, tt.format))
			if tt.format == OutputList {
				if len(tt.items) == 0 {
					assert.Contains(t, output.String(), "No workspaces found")
				} else {
					assert.Contains(t, output.String(), "* staging")
					assert.Contains(t, output.String(), "  default")
				}
				return
			}
			data := output.Bytes()
			var err error
			if tt.format == OutputYAML {
				data, err = yaml.YAMLToJSON(data)
				require.NoError(t, err)
			}
			var got workspaceList
			require.NoError(t, json.Unmarshal(data, &got))
			assert.Equal(t, tt.items, got)
		})
	}
}
