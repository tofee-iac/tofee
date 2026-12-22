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
)

func TestChangeSymbolColours(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, line, want string }{
		{"create", "  + name = value", "  " + ansiGreen + "+" + ansiReset + " name = value"},
		{"update", "~ name = value", ansiYellow + "~" + ansiReset + " name = value"},
		{"delete", "- name = value", ansiRed + "-" + ansiReset + " name = value"},
		{"replacement", "-/+ resource", ansiRed + "-" + ansiReset + "/" + ansiGreen + "+" + ansiReset + " resource"},
	} {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.Equal(t, tt.want, colorizeLine(tt.line)) })
	}
}
