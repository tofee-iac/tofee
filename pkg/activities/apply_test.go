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

package activities

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofu"
)

func TestApplyActivityDispatch(t *testing.T) {
	for _, tt := range []struct {
		name    string
		input   ApplyInput
		command string
		failure bool
	}{
		{name: "apply", command: tofu.OperationApply},
		{
			name: "import", input: ApplyInput{Import: &tofu.ImportInput{Address: "aws_s3_bucket.example", ID: "bucket"}},
			command: tofu.OperationImport,
		},
		{name: "remove", input: ApplyInput{RemoveAddresses: []string{"aws_s3_bucket.example"}}, command: "state rm"},
		{
			name: "move", input: ApplyInput{Move: &tofu.StateMoveInput{Source: "terraform_data.old", Destination: "terraform_data.new"}},
			command: "state mv",
		},
		{name: "push", input: ApplyInput{Push: &tofu.StatePushInput{State: []byte(`{"version":4}`)}}, command: "state push"},
		{name: "replace provider", input: ApplyInput{ReplaceProvider: &tofu.StateReplaceProviderInput{
			From: "old/provider",
			To:   "new/provider",
		}}, command: "state replace-provider"},
		{name: "untaint", input: ApplyInput{Untaint: &tofu.UntaintInput{Address: "terraform_data.example"}}, command: tofu.OperationUntaint},
		{name: "preserves events on failure", command: tofu.OperationApply, failure: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("shell executable fixture requires a Unix host")
			}
			dir := t.TempDir()
			bin := t.TempDir()
			record := filepath.Join(dir, "arguments")
			script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TOFEE_TEST_ARGS\"\nprintf '%s\\n' \"$TOFEE_TEST_OUTPUT\"\nexit \"$TOFEE_TEST_EXIT\"\n"
			require.NoError(t, os.WriteFile(filepath.Join(bin, "tofu"), []byte(script), 0o600))
			require.NoError(t, os.Chmod(filepath.Join(bin, "tofu"), 0o700))
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("TOFEE_TEST_ARGS", record)
			t.Setenv("TOFEE_TEST_OUTPUT", `{"type":"apply_complete"}`)
			t.Setenv("TOFEE_TEST_EXIT", "0")
			if tt.failure {
				t.Setenv("TOFEE_TEST_EXIT", "1")
			}
			adapter, err := tofu.New("http://backend", "")
			require.NoError(t, err)
			instance := &Activities{tf: adapter}
			input := tt.input
			input.Dir = dir
			var stdout, stderr bytes.Buffer
			events, err := instance.executeApply(t.Context(), &input, "default", "", &commandOutput{Stdout: &stdout, Stderr: &stderr})
			assert.Equal(t, tt.failure, err != nil)
			require.Len(t, events, 1)
			assert.Equal(t, tofu.MessageApplyComplete, events[0].Type)
			data, err := os.ReadFile(record)
			require.NoError(t, err)
			assert.Contains(t, strings.ReplaceAll(string(data), "\n", " "), tt.command)
		})
	}
}
