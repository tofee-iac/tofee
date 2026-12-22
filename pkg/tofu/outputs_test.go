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
	"sigs.k8s.io/yaml"
)

func TestOutputsRender(t *testing.T) {
	t.Parallel()
	outputs := Outputs{
		"public":         {Type: json.RawMessage(`"string"`), Value: json.RawMessage(`"hello"`)},
		testSecretOutput: {Sensitive: true, Type: json.RawMessage(`"string"`), Value: json.RawMessage(`"dummy-secret"`)},
	}
	for _, tt := range []struct {
		name    string
		format  UIOutput
		output  string
		show    bool
		invalid bool
	}{
		{"table redacts", OutputTable, "", false, false},
		{"table reveals", OutputTable, "", true, false},
		{"named table redacts", OutputTable, testSecretOutput, false, false},
		{"JSON preserves metadata", OutputJSON, "", false, false},
		{"YAML preserves metadata", OutputYAML, "", false, false},
		{"named JSON is value", OutputJSON, testSecretOutput, false, false},
		{
			"named YAML is value", OutputYAML, testSecretOutput,
			false, false,
		},
		{"missing name", OutputJSON, "missing", false, true},
		{"unknown format", "xml", "", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var output bytes.Buffer
			err := outputs.Render(&output, tt.format, tt.output, tt.show)
			if tt.invalid {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tt.format == OutputTable {
				if tt.show {
					assert.Contains(t, output.String(), "dummy-secret")
				} else {
					assert.NotContains(t, output.String(), "dummy-secret")
					assert.Contains(t, output.String(), "(sensitive value)")
				}
			} else {
				data := output.Bytes()
				if tt.format == OutputYAML {
					data, err = yaml.YAMLToJSON(data)
					require.NoError(t, err)
				}
				if tt.output != "" {
					assert.JSONEq(t, `"dummy-secret"`, string(data))
				} else {
					var got Outputs
					require.NoError(t, json.Unmarshal(data, &got))
					assert.Equal(t, outputs, got)
					var document map[string]map[string]json.RawMessage
					require.NoError(t, json.Unmarshal(data, &document))
					assert.Contains(t, document["public"], "sensitive")
				}
			}
			assert.True(t, outputs[testSecretOutput].Sensitive, "rendering must not mutate the stored sensitive flag")
		})
	}
}
