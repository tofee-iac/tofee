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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

func TestRenderStateFormats(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		format    UIOutput
		show      bool
		resources bool
	}{
		{name: "table redacts", format: OutputTable},
		{name: "table reveals", format: OutputTable, show: true},
		{name: "JSON", format: OutputJSON},
		{name: "YAML", format: OutputYAML},
		{name: "table lists resources", format: OutputTable, resources: true},
		{name: "JSON retains resources", format: OutputJSON, resources: true},
		{name: "YAML retains resources", format: OutputYAML, resources: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			state := []byte(`{"version":4,"outputs":{"token":{"sensitive":true,"type":"string","value":"test-secret"}}}`)
			if tt.resources {
				state = []byte(testStateDocument)
			}
			var out bytes.Buffer
			require.NoError(t, RenderState(&out, state, tt.format, tt.show))
			if tt.format == OutputTable {
				if tt.resources {
					assert.Equal(t, "RESOURCE\naws_s3_bucket.example[\"east\"]\ndata.aws_region.current\n"+
						"module.network.terraform_data.node[0]\n", out.String())
				} else {
					assert.Contains(t, out.String(), "No resources found")
					assert.Equal(t, tt.show, bytes.Contains(out.Bytes(), []byte("test-secret")))
				}
			} else {
				data := out.Bytes()
				var err error
				if tt.format == OutputYAML {
					data, err = yaml.YAMLToJSON(data)
					require.NoError(t, err)
				}
				assert.JSONEq(t, string(state), string(data))
			}
		})
	}
}
