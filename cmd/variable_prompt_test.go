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
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofu"
)

func TestReadVariableLine(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, input, want string
		invalid           bool
	}{
		{"newline", "value\n", testVariableValue, false},
		{"CRLF", "value\r\n", testVariableValue, false},
		{"spaces preserved", "  value  \n", "  value  ", false},
		{"EOF", testVariableValue, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := readVariableLine(strings.NewReader(tt.input))
			assert.Equal(t, tt.invalid, err != nil)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestVariablePromptFormatting(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		variable tofu.VariablePrompt
		label    string
	}{
		{"normal", tofu.VariablePrompt{Name: testCLIName, Description: "Resource name"}, "var.name"},
		{"ephemeral", tofu.VariablePrompt{Name: "token", Description: "Line one\nLine two", Ephemeral: true}, "var.token (ephemeral)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := &cobra.Command{}
			cmd.PersistentFlags().Bool("no-color", true, "")
			var output bytes.Buffer
			cmd.SetErr(&output)
			require.NoError(t, writeVariablePrompt(cmd, tt.variable))
			assert.Contains(t, output.String(), tt.label)
			assert.Contains(t, output.String(), strings.ReplaceAll(tt.variable.Description, "\n", "\n  "))
			assert.Contains(t, output.String(), "Enter a value:")
			assert.NotContains(t, output.String(), "\x1b[")
		})
	}
}
