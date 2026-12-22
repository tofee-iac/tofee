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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatePushAdapter(t *testing.T) {
	for _, tt := range []struct {
		name, summary string
		force         bool
	}{
		{name: "normal push"}, {name: "force push", force: true}, {name: "lineage conflict", summary: "Failed to write the imported state"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			adapter, dir, record := mutationFixture(t, tt.summary)
			state := []byte(`{"version":4,"serial":2}`)
			events, err := adapter.StatePush(t.Context(), "test", dir, &StatePushInput{State: state, Force: tt.force}, 0, nil, nil)
			if tt.summary == "" {
				require.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrInvalidStatePush)
				assert.True(t, IsNotRetryable(err))
			}
			assert.Len(t, events, 1)
			args, _ := readCommandRecord(t, record)
			path := filepath.Join(dir, PushedStateFile)
			contents, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, state, contents)
			want := []string{FlagChdir, dir, CommandState, CommandStatePush, FlagJSON, testImmediateLockFlag}
			if tt.force {
				want = append(want, "-force")
			}
			want = append(want, path)
			assert.Equal(t, want, args)
		})
	}
}
