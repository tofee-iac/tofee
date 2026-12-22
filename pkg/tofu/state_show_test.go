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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStateInstance(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, data, address string
		invalid             bool
	}{
		{"preserves raw fields", testStateDocument, `aws_s3_bucket.example["east"]`, false},
		{"missing", testStateDocument, "missing.resource", true},
		{"no state", "", testResourceAddress, true},
		{"malformed", `{`, testResourceAddress, true},
		{"unsupported version", `{"version":99}`, testResourceAddress, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raw, err := StateInstance([]byte(tt.data), tt.address)
			if tt.invalid {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			var value map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(raw, &value))
			assert.JSONEq(t, `{"preserved":true}`, string(value["custom_field"]))
			assert.JSONEq(t, `{"id":"current"}`, string(value["attributes"]))
		})
	}
}
