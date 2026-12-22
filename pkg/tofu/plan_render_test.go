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

package tofu

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanRendering(t *testing.T) {
	t.Parallel()
	details := json.RawMessage(`{"format_version":"1.0","resource_changes":[{"address":"terraform_data.example","mode":"managed",
  "type":"terraform_data","name":"example","change":{"actions":["delete","create"],"before":{"input":"old",
  	"token":"old-secret"},
  "after":{"input":"new","token":"new-secret","id":null},"before_sensitive":{"token":true},"after_sensitive":{"token":true},
  "after_unknown":{"id":true},"replace_paths":[["input"]]}}]}`)
	for _, tt := range []struct {
		name   string
		format UIOutput
		color  bool
	}{
		{"plain diff", OutputTable, false}, {"coloured diff", OutputTable, true}, {"JSON", OutputJSON, true}, {"YAML", OutputYAML, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := &UIResult{Operation: OperationPlan, Details: details, PlanID: "plan:test"}
			var output bytes.Buffer
			require.NoError(t, result.Render(&output, tt.format, RenderOptions{Color: tt.color}))
			if tt.format != OutputTable {
				assert.NotContains(t, output.String(), "\x1b[")
				assert.Contains(t, output.String(), "new-secret")
				return
			}
			assert.NotContains(t, output.String(), "old-secret")
			assert.NotContains(t, output.String(), "new-secret")
			assert.Contains(t, output.String(), "must be replaced")
			assert.Contains(t, output.String(), "# forces replacement")
			assert.Contains(t, output.String(), "(known after apply)")
			assert.Contains(t, output.String(), "plan:test")
			assert.Equal(t, tt.color, bytes.Contains(output.Bytes(), []byte("\x1b[")))
		})
	}
}
