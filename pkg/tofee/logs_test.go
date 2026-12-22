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
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogPath(t *testing.T) {
	for _, tt := range []struct {
		name, state string
		useState    bool
	}{
		{name: "home default"}, {name: "absolute XDG state", useState: true}, {name: "relative XDG ignored", state: "relative"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			state := tt.state
			if tt.useState {
				state = t.TempDir()
			}
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("LOCALAPPDATA", home)
			t.Setenv("XDG_STATE_HOME", state)
			got, err := GetLogPath()
			require.NoError(t, err)
			assert.True(t, filepath.IsAbs(got))
			want := filepath.Join(home, ".local", "state", "tofee", "tofee.log")
			switch runtime.GOOS {
			case "darwin":
				want = filepath.Join(home, "Library", "Logs", "tofee", "tofee.log")
			case "windows":
				want = filepath.Join(home, "tofee", "logs", "tofee.log")
			default:
				if tt.useState {
					want = filepath.Join(state, "tofee", "tofee.log")
				}
			}
			assert.Equal(t, want, got)
		})
	}
}
