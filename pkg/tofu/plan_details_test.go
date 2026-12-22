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
)

func TestShowPlanDetails(t *testing.T) {
	for _, tt := range []struct {
		name, document string
		invalid        bool
	}{
		{"valid plan", `{"format_version":"1.0","resource_changes":[]}`, false}, {"malformed JSON", "{", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := fakeTofu(t)
			t.Setenv("TOFEE_TEST_SHOW", tt.document)
			adapter, err := New("http://backend", "")
			require.NoError(t, err)
			var stderr bytes.Buffer
			details, err := adapter.showPlan(t.Context(), "test", "/execution", PlanFile, nil, &stderr)
			if tt.invalid {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.JSONEq(t, tt.document, string(details))
			}
			assert.Empty(t, stderr.String())
			args, _ := readCommandRecord(t, record)
			assert.Equal(t, []string{FlagChdir, "/execution", testShowCommand, FlagJSON, PlanFile}, args)
		})
	}
}
