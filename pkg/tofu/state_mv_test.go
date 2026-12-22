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

func TestStateMoveAdapter(t *testing.T) {
	for _, tt := range []struct {
		name, summary string
		invalid       bool
	}{
		{name: testSuccessCase},
		{name: "invalid source", summary: "Invalid source address", invalid: true},
		{name: "invalid move", summary: "Invalid state move request", invalid: true},
		{name: testTransientCase, summary: testTransientDiagnostic},
	} {
		t.Run(tt.name, func(t *testing.T) {
			adapter, dir, record := mutationFixture(t, tt.summary)
			input := StateMoveInput{Source: "terraform_data.old", Destination: "terraform_data.new"}
			events, err := adapter.StateMove(t.Context(), "test", dir, &input, 0, nil, nil)
			if tt.summary == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Equal(t, tt.invalid, IsNotRetryable(err))
			}
			if tt.invalid {
				assert.ErrorIs(t, err, ErrInvalidStateAddress)
			}
			require.Len(t, events, 1)
			args, _ := readCommandRecord(t, record)
			assert.Equal(t, append([]string{FlagChdir, dir}, []string{
				CommandState, CommandStateMove, FlagJSON, testImmediateLockFlag,
				input.Source, input.Destination,
			}...), args)
		})
	}
}
