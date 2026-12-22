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
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofu"
)

const (
	testVarFlag       = "--var"
	testVariableValue = "value"
)

const (
	testCLIResource        = "terraform_data.example"
	testCLIName            = "name"
	testCLIPlanID          = "plan:test"
	testDestroyFlag        = "--destroy"
	testAddressA           = "a.b"
	testAddressB           = "a.c"
	testMissingAddressCase = "missing resource"
)

func TestVariableFlags(t *testing.T) {
	for _, tt := range []struct {
		name    string
		args    []string
		invalid bool
	}{
		{name: "ordered flags", args: []string{testVarFlag, "name=first", "--var-file", "FILE", testVarFlag, "name=last"}},
		{name: "missing equals", args: []string{testVarFlag, testCLIName}, invalid: true},
		{name: "empty name", args: []string{testVarFlag, "=value"}, invalid: true},
		{name: "missing variable file", args: []string{"--var-file", "does-not-exist.tfvars"}, invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.tfvars")
			require.NoError(t, os.WriteFile(path, []byte(`name="middle"`), 0o600))
			args := append([]string(nil), tt.args...)
			for i, value := range args {
				if value == "FILE" {
					args[i] = path
				}
			}
			var opts commonOpts
			cmd := &cobra.Command{}
			opts.addVariableFlags(cmd)
			err := cmd.ParseFlags(args)
			if tt.invalid {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tofu.VariableInputs{{Value: "name=first"}, {
				FileName: filepath.Base(path),
				Contents: []byte(`name="middle"`),
			}, {Value: "name=last"}}, opts.Variables)
		})
	}
}

func TestPrepareFilePath(t *testing.T) {
	for _, tt := range []struct {
		name                     string
		destroy, saved, explicit bool
	}{
		{name: "ordinary plan"},
		{name: "destroy ignores source", destroy: true, explicit: true},
		{name: "saved plan ignores source", saved: true, explicit: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var opts commonOpts
			cmd := &cobra.Command{}
			opts.addFlags(cmd)
			cmd.Flags().Bool("destroy", false, "")
			source := t.TempDir()
			require.NoError(t, cmd.Flags().Set("file-path", source))
			if tt.destroy {
				require.NoError(t, cmd.Flags().Set("destroy", "true"))
			}
			var output bytes.Buffer
			cmd.SetErr(&output)
			var args []string
			if tt.saved {
				args = []string{"plan:saved"}
			}
			require.NoError(t, opts.prepareFilePath(cmd, args))
			if tt.destroy || tt.saved {
				assert.Empty(t, opts.FilePath)
				assert.Contains(t, output.String(), "--file-path is ignored")
			} else {
				assert.Equal(t, source, opts.FilePath)
			}
		})
	}
}
