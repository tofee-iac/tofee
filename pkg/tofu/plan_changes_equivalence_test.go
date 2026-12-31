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
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testEmptyPlanChecks = `"checks":[]`

const testNoopResource = `{"address":"terraform_data.context","change":{"actions":["no-op"],"before":7,"after":7}}`

func TestPlanChangesEquivalent(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, before, after string
		want, invalid       bool
	}{
		{name: "identical", want: true},
		{name: "new state context", before: `"configuration":`, after: `"prior_state":{"serial":99},"configuration":`, want: true},
		{name: "new planned state", before: `"resources":[]`, after: `"resources":[{"address":"unrelated"}]`, want: true},
		{name: "unrelated resource no-op", before: `"resource_changes":[`, after: `"resource_changes":[` + testNoopResource + `,`, want: true},
		{
			name: "unrelated output no-op", before: `"output_changes":{`,
			after: `"output_changes":{"context":{"actions":["no-op"],"before":7,"after":7},`, want: true,
		},
		{name: "engine upgrade", before: "1.13.13", after: "1.13.14", want: true},
		{name: "different value", before: `"after":{"input":"approved"}`, after: `"after":{"input":"conflict"}`},
		{name: "different before value", before: `"before":{"input":"old"}`, after: `"before":{"input":"newer"}`},
		{name: "changed output", before: `"after":"approved"`, after: `"after":"conflict"`},
		{name: "unknown changed", before: `"id":true`, after: `"id":false`},
		{name: "sensitivity changed", before: `"input":true`, after: `"input":false`},
		{name: "replacement order", before: `["delete","create"]`, after: `["create","delete"]`},
		{name: "configuration changed", before: `"root_module":{}`, after: `"root_module":{"new_config":true}`},
		{name: "provider config changed", before: `"configuration":{`, after: `"configuration":{"provider_config":{"aws":{}},`},
		{name: "unexpected drift", before: `"resource_drift":[]`, after: `"resource_drift":[{"address":"unrelated"}]`},
		{name: "checks changed", before: testEmptyPlanChecks, after: `"checks":[{"status":"unknown"}]`},
		{name: "unknown metadata", before: testEmptyPlanChecks, after: `"checks":[],"new_operation":true`},
		{name: "large integer changed", before: "9007199254740992", after: "9007199254740993"},
		{name: "invalid resources", before: `"resource_changes":[`, after: `"resource_changes":{`, invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			replacement := testEquivalentPlan
			if tt.before != "" {
				require.Contains(t, replacement, tt.before)
				replacement = strings.Replace(replacement, tt.before, tt.after, 1)
			}
			got, err := PlanChangesEquivalent(json.RawMessage(testEquivalentPlan), json.RawMessage(replacement))
			if tt.invalid {
				require.Error(t, err)
				assert.False(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			if tt.want && tt.before != "" && tt.name != "engine upgrade" {
				strict, err := PlansEquivalent(json.RawMessage(testEquivalentPlan), json.RawMessage(replacement))
				require.NoError(t, err)
				assert.False(t, strict, "version recovery must retain its stricter comparison")
			}
		})
	}
}

func TestPlanChangesEquivalentPreservesNoopEffects(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, extra string }{
		{name: "resource move", extra: `"previous_address":"terraform_data.previous",`},
		{name: "resource import", extra: `"change":{"actions":["no-op"],"before":7,"after":7,"importing":{"id":"new"}},`},
		{name: "unknown result", extra: `"change":{"actions":["no-op"],"before":7,"after":7,"after_unknown":true},`},
		{name: "output sensitivity", extra: `"change":{"actions":["no-op"],"before":7,"after":7,"after_sensitive":true},`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var resource map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(testNoopResource), &resource))
			var extra map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte("{"+strings.TrimSuffix(tt.extra, ",")+"}"), &extra))
			maps.Copy(resource, extra)
			encoded, err := json.Marshal(resource)
			require.NoError(t, err)
			replacement := strings.Replace(testEquivalentPlan, `"resource_changes":[`, `"resource_changes":[`+string(encoded)+`,`, 1)
			equivalent, err := PlanChangesEquivalent(json.RawMessage(testEquivalentPlan), json.RawMessage(replacement))
			require.NoError(t, err)
			assert.False(t, equivalent)
		})
	}
}

func TestPlanChangesEquivalentRejectsIncompleteData(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, fields string }{
		{name: "missing comparison data"},
		{name: "invalid resource list", fields: `"resource_changes":{},`},
		{name: "invalid resource record", fields: `"resource_changes":[null],`},
		{name: "missing address", fields: `"resource_changes":[{"change":{"actions":["create"]}}],`},
		{name: "missing actions", fields: `"resource_changes":[{"address":"a.b","change":{}}],`},
		{name: "duplicate address", fields: `"resource_changes":[{"address":"a.b","change":{"actions":["create"]}},` +
			`{"address":"a.b","change":{"actions":["delete"]}}],`},
		{name: "invalid outputs", fields: `"output_changes":[],`},
		{name: "invalid output record", fields: `"output_changes":{"x":null},`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raw := "{}"
			if tt.fields != "" {
				raw = `{` + tt.fields + `"format_version":"1.0","planned_values":{}}`
			}
			got, err := PlanChangesEquivalent(json.RawMessage(testEquivalentPlan), json.RawMessage(raw))
			require.Error(t, err)
			assert.False(t, got)
		})
	}
}

func TestPlanChangesEquivalentResourceSets(t *testing.T) {
	t.Parallel()
	first := `{"address":"a.first","change":{"actions":["update"],"before":1,"after":2}}`
	second := `{"address":"a.second","change":{"actions":["create"],"before":null,"after":3}}`
	third := `{"address":"a.third","change":{"actions":["delete"],"before":4,"after":null}}`
	wrap := func(entries string) json.RawMessage {
		return json.RawMessage(`{"format_version":"1.0","planned_values":{},"resource_changes":[` + entries + `]}`)
	}
	for _, tt := range []struct {
		name, entries string
		want          bool
	}{
		{name: "resource ordering is irrelevant", entries: second + "," + first, want: true},
		{name: "missing approved action", entries: first},
		{name: "extra unapproved action", entries: first + "," + second + "," + third},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := PlanChangesEquivalent(wrap(first+","+second), wrap(tt.entries))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
