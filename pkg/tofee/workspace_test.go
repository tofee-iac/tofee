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
)

func TestWorkspaceNames(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		valid bool
	}{
		{"default", true}, {"Prod_1", true}, {"dev-east", true}, {"", false}, {" ", false}, {"a/b", false}, {"a:b", false}, {
			"a b",
			false,
		}, {"../dev", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateWorkspaceName(tt.name)
			if tt.valid {
				assert.NoError(t, err)
				got, err := GetWorkspaceNameFromWorkflowID(GetWorkflowIDFromWorkspaceName(tt.name))
				assert.NoError(t, err)
				assert.Equal(t, tt.name, got)
			} else {
				assert.Error(t, err)
			}
		})
	}
}
