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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

func TestNoChangesRendering(t *testing.T) {
	t.Parallel()
	for _, format := range []UIOutput{OutputTable, OutputJSON, OutputYAML} {
		t.Run(string(format), func(t *testing.T) {
			t.Parallel()
			changes := false
			result := &UIResult{Operation: OperationPlan, Status: StatusSucceeded, HasChanges: &changes}
			var output bytes.Buffer
			require.NoError(t, result.Render(&output, format))
			if format == OutputTable {
				assert.Equal(t, "No changes.\n", output.String())
				return
			}
			data := output.Bytes()
			var err error
			if format == OutputYAML {
				data, err = yaml.YAMLToJSON(data)
				require.NoError(t, err)
			}
			var got UIResult
			require.NoError(t, json.Unmarshal(data, &got))
			require.NotNil(t, got.HasChanges)
			assert.False(t, *got.HasChanges)
			assert.Empty(t, got.PlanID)
		})
	}
}

func TestDecodeUIEvents(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, input string
		count       int
		invalid     bool
	}{
		{"empty", "", 0, false},
		{"multiple", `{"type":"outputs"}` + "\n" + `{"type":"change_summary"}`, 2, false},
		{"preserves preceding events", `{"type":"apply_complete"}` + "\n{", 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			events, err := decodeUIEvents(strings.NewReader(tt.input))
			assert.Equal(t, tt.invalid, err != nil)
			assert.Len(t, events, tt.count)
		})
	}
}
