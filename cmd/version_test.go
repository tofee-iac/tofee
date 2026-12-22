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
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersionCommand(t *testing.T) {
	for _, tt := range []struct {
		name, document string
		invalid        bool
	}{
		{"engine version", `{"terraform_version":"1.13.0"}`, false}, {"invalid engine response", `{`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("shell fixture requires Unix")
			}
			bin := t.TempDir()
			path := filepath.Join(bin, "tofu")
			require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s\\n' \"$TOFEE_VERSION_RESPONSE\"\n"), 0o600))
			require.NoError(t, os.Chmod(path, 0o700))
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("TOFEE_VERSION_RESPONSE", tt.document)
			command := newVersionCmd()
			command.SetContext(t.Context())
			var output bytes.Buffer
			command.SetOut(&output)
			err := command.RunE(command, nil)
			if tt.invalid {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Contains(t, output.String(), "OpenTofu: 1.13.0")
				assert.Contains(t, output.String(), "Version: "+Version)
				assert.Contains(t, output.String(), "Git commit: "+GitCommit)
			}
		})
	}
}
