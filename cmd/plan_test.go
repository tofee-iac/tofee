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

package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanModeFlags(t *testing.T) {
	for _, tt := range []struct {
		name         string
		args         []string
		valid        bool
		replacements []string
	}{
		{name: "normal", valid: true},
		{name: "destroy", args: []string{testDestroyFlag}, valid: true},
		{name: "refresh", args: []string{"--refresh-only"}, valid: true},
		{
			name: "repeated replacements", args: []string{"--replace=a.b", "--replace=a.c"},
			valid: true, replacements: []string{testAddressA, testAddressB},
		},
		{name: "destroy and replace", args: []string{testDestroyFlag, "--replace=a.b"}, replacements: []string{testAddressA}},
		{name: "destroy and refresh", args: []string{testDestroyFlag, "--refresh-only"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := newPlanCmd(nil)
			require.NoError(t, command.ParseFlags(tt.args))
			assert.Equal(t, tt.valid, command.ValidateFlagGroups() == nil)
			replacements, err := command.Flags().GetStringArray("replace")
			require.NoError(t, err)
			if len(tt.replacements) == 0 {
				assert.Empty(t, replacements)
			} else {
				assert.Equal(t, tt.replacements, replacements)
			}
			assert.NoError(t, command.ValidateArgs(nil))
			assert.Error(t, command.ValidateArgs([]string{"unexpected"}))
		})
	}
}
