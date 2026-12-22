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

package activities

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveVariableEnvironment(t *testing.T) {
	for _, tt := range []struct {
		name      string
		overrides map[string]string
		want      string
	}{
		{name: "worker fallback", want: "worker"},
		{name: "client overrides worker", overrides: map[string]string{"tofee_test_name": "client", "workspace": "ignored"}, want: "client"},
		{name: "explicit empty value", overrides: map[string]string{"tofee_test_name": ""}, want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TF_VAR_tofee_test_name", "worker")
			t.Setenv("TF_VAR_workspace", "incorrect")
			got, err := (&Activities{}).ResolveVariableEnvironment(t.Context(), tt.overrides)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got["tofee_test_name"])
			assert.NotContains(t, got, "workspace")
			if tt.overrides != nil {
				assert.Equal(t, tt.want, tt.overrides["tofee_test_name"])
			}
		})
	}
}
