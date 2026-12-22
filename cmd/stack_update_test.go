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
	"bytes"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofu"
)

func TestStreamLogLevels(t *testing.T) {
	previous := log.Logger
	t.Cleanup(func() { log.Logger = previous })
	for _, tt := range []struct {
		name    string
		level   zerolog.Level
		visible bool
	}{
		{"info", zerolog.InfoLevel, false}, {"debug", zerolog.DebugLevel, true}, {"trace", zerolog.TraceLevel, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log.Logger = zerolog.Nop().Level(tt.level)
			var output bytes.Buffer
			require.NoError(t, renderStreamEvent(&output)(tofu.StreamEvent{Stage: "plan", Attempt: 2, Text: "working"}))
			assert.Equal(t, tt.visible, bytes.Contains(output.Bytes(), []byte("[plan attempt 2] working")))
		})
	}
}
