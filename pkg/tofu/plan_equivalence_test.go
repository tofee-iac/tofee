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
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testEquivalentPlan = `{
	"format_version":"1.0","terraform_version":"1.13.13","timestamp":"2026-12-29T00:00:00Z",
	"planned_values":{"root_module":{"resources":[]}},
	"resource_changes":[{"address":"terraform_data.approved","change":{
		"actions":["delete","create"],"before":{"input":"old"},"after":{"input":"approved"},
		"after_unknown":{"id":true},"before_sensitive":{},"after_sensitive":{"input":true},
		"replace_paths":[["input"]]}}],
	"output_changes":{"name":{"actions":["update"],"before":"old","after":"approved"}},
	"variables":{"name":{"value":"approved"}},
	"configuration":{"root_module":{}},"checks":[],"resource_drift":[],
	"large_number":9007199254740992
}`

func TestPlansEquivalent(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, before, after string
		want                bool
	}{
		{name: "identical", want: true},
		{name: "engine version", before: "1.13.13", after: "1.13.14", want: true},
		{name: "timestamp", before: "2026-12-29T00:00:00Z", after: "2026-12-30T00:00:00Z", want: true},
		{name: "resource value", before: `"after":{"input":"approved"}`, after: `"after":{"input":"different"}`},
		{name: "resource address", before: "terraform_data.approved", after: "terraform_data.other"},
		{name: "replacement ordering", before: `["delete","create"]`, after: `["create","delete"]`},
		{name: "unknown value", before: `"id":true`, after: `"id":false`},
		{name: "sensitive marker", before: `"input":true`, after: `"input":false`},
		{name: "output value", before: `"after":"approved"`, after: `"after":"different"`},
		{name: "variable input", before: `"value":"approved"`, after: `"value":"different"`},
		{name: "large integer", before: "9007199254740992", after: "9007199254740993"},
		{name: "format version", before: `"format_version":"1.0"`, after: `"format_version":"1.1"`},
		{name: "new field", before: `"checks":[]`, after: `"checks":[],"new_field":true`},
		{name: "state-only change", before: `"resource_drift":[]`, after: `"resource_drift":[{"address":"terraform_data.approved"}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			replacement := testEquivalentPlan
			if tt.before != "" {
				require.Contains(t, replacement, tt.before)
				replacement = strings.Replace(replacement, tt.before, tt.after, 1)
			}
			got, err := PlansEquivalent(json.RawMessage(testEquivalentPlan), json.RawMessage(replacement))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPlansEquivalentRejectsInvalidData(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, data string }{
		{name: "absent plan data"},
		{name: "invalid plan JSON", data: "{"},
		{name: "null", data: "null"},
		{name: "missing fields", data: "{}"},
		{name: "missing values", data: `{"format_version":"1.0"}`},
		{name: "wrong values type", data: `{"format_version":"1.0","planned_values":[]}`},
		{name: "unsupported format", data: `{"format_version":"2.0","planned_values":{}}`},
		{name: "wrong format type", data: `{"format_version":1,"planned_values":{}}`},
		{name: "trailing document", data: testEquivalentPlan + `{}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, pair := range [][2]string{{tt.data, testEquivalentPlan}, {testEquivalentPlan, tt.data}} {
				equivalent, err := PlansEquivalent(json.RawMessage(pair[0]), json.RawMessage(pair[1]))
				require.Error(t, err)
				assert.False(t, equivalent)
			}
		})
	}
}

func TestPlansEquivalentIgnoresJSONFormatting(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, data string }{
		{name: "whitespace", data: ` { "format_version": "1.0", "planned_values": {} } `},
		{name: "object ordering", data: `{"planned_values":{},"format_version":"1.0"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := PlansEquivalent(json.RawMessage(`{"format_version":"1.0","planned_values":{}}`), json.RawMessage(tt.data))
			require.NoError(t, err)
			assert.True(t, got)
		})
	}
}
