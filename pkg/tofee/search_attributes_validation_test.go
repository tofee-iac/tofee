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

package tofee

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.temporal.io/api/enums/v1"
)

func TestMissingSearchAttributes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name                string
		complete, wrongType bool
		missing             int
		invalid             bool
	}{
		{name: "all missing", missing: len(searchAttributes)},
		{name: "already prepared", complete: true},
		{name: "wrong type", complete: true, wrongType: true, invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			registered := map[string]enums.IndexedValueType{}
			if tt.complete {
				for name, kind := range searchAttributes {
					registered[name.String()] = kind
				}
			}
			if tt.wrongType {
				registered[SA_REVISION_ID.String()] = enums.INDEXED_VALUE_TYPE_TEXT
			}
			registered["UnrelatedAttribute"] = enums.INDEXED_VALUE_TYPE_KEYWORD
			got, err := missingSearchAttributes(registered)
			assert.Equal(t, tt.invalid, err != nil)
			assert.Len(t, got, tt.missing)
			assert.Equal(t, enums.INDEXED_VALUE_TYPE_KEYWORD, registered["UnrelatedAttribute"])
			if tt.wrongType {
				assert.Equal(t, enums.INDEXED_VALUE_TYPE_TEXT, registered[SA_REVISION_ID.String()])
			}
		})
	}
}
