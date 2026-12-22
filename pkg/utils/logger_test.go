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

package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLineWriter(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name          string
		chunks, lines []string
		pending       string
	}{
		{name: "empty"},
		{"chunk boundaries", []string{"fir", "st\r\nsecond\n\npar", "tial"}, []string{"first", "second", ""}, "partial"},
		{"complete lines", []string{"one\ntwo\n"}, []string{"one", "two"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			writer := &LineWriter{LogLine: func(line string) { got = append(got, line) }}
			for _, chunk := range tt.chunks {
				n, err := writer.Write([]byte(chunk))
				require.NoError(t, err)
				assert.Equal(t, len(chunk), n)
			}
			assert.Equal(t, tt.lines, got)
			writer.Flush()
			writer.Flush()
			want := tt.lines
			if tt.pending != "" {
				want = append(append([]string(nil), want...), tt.pending)
			}
			assert.Equal(t, want, got)
		})
	}
}
