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

package workspace

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigureDriftFlags(t *testing.T) {
	for _, tt := range []struct {
		name    string
		args    []string
		jitter  string
		targets []string
	}{
		{"defaults", nil, "0s", nil},
		{
			"jitter and destinations",
			[]string{"--jitter=30s", "--notify-target=notify.one", "--notify-target=notify.two"},
			"30s",
			[]string{"notify.one", "notify.two"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := newDriftConfigureCmd(nil)
			require.NoError(t, command.ParseFlags(tt.args))
			jitter, err := command.Flags().GetDuration("jitter")
			require.NoError(t, err)
			assert.Equal(t, tt.jitter, jitter.String())
			targets, err := command.Flags().GetStringArray("notify-target")
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.targets, targets)
		})
	}
}
