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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVariablePromptMetadata(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		events UIEvents
		want   VariablePrompt
	}{
		{"fallback hides input", nil, VariablePrompt{Name: testTokenName, Sensitive: true}},
		{
			"recorded metadata",
			UIEvents{{Variable: &VariablePrompt{
				Name: testTokenName, Description: "API token", Sensitive: true,
				Ephemeral: true,
			}}},
			VariablePrompt{Name: testTokenName, Description: "API token", Sensitive: true, Ephemeral: true},
		},
	} {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.Equal(t, tt.want, tt.events.VariablePrompt(testTokenName)) })
	}
}

func TestLoadVariablePrompts(t *testing.T) {
	for _, tt := range []struct {
		name, document string
		invalid        bool
	}{
		{"metadata", `{"root_module":{"variables":{"name":{"description":"Resource name","sensitive":false}}}}`, false},
		{"absent metadata", `{"root_module":{}}`, true},
		{"invalid JSON", `{`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fakeTofu(t)
			t.Setenv("TOFEE_TEST_SHOW", tt.document)
			adapter, err := New("http://backend", "")
			require.NoError(t, err)
			prompts, err := adapter.variablePrompts(t.Context(), "test", "/execution")
			if tt.invalid {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "Resource name", prompts["name"].Description)
				assert.False(t, prompts["name"].Sensitive)
			}
		})
	}
}
