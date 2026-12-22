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

func TestVariableInputs(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		inputs VariableInputs
	}{
		{testEmptyCase, nil},
		{"ordered values and files", VariableInputs{
			{Value: "name=first"},
			{
				FileName: "../settings.tfvars",
				Contents: []byte(`name = "middle"`),
			},
			{Value: "name=last"},
			{FileName: "settings.tfvars.json", Contents: []byte(`{"enabled":true}`)},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			args, err := tt.inputs.Args(dir)
			require.NoError(t, err)
			require.Len(t, args, len(tt.inputs)*2)
			for index, input := range tt.inputs {
				if input.FileName == "" {
					assert.Equal(t, []string{FlagVar, input.Value}, args[index*2:index*2+2])
					continue
				}
				assert.Equal(t, FlagVarFile, args[index*2])
				path := args[index*2+1]
				relative, err := filepath.Rel(filepath.Join(dir, DataDirectory, VariableInputDirectory), path)
				require.NoError(t, err)
				assert.True(t, filepath.IsLocal(relative))
				data, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, input.Contents, data)
				extension := ".tfvars"
				if filepath.Ext(input.FileName) == ".json" {
					extension = ".json"
				}
				assert.Equal(t, extension, filepath.Ext(path))
			}
		})
	}
}

func TestReadVariableEnvironment(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		entries []string
		want    map[string]string
		keys    []string
	}{
		{testEmptyCase, nil, map[string]string{}, []string{}},
		{
			"duplicates and embedded equals",
			[]string{
				"PATH=/bin", "TF_VAR_name=first", "TF_VAR_token=a=b=c", "TF_VAR_name=last",
				"TF_VAR_=ignored", "TF_VAR_bad",
			},
			map[string]string{testVariableName: "last", testTokenName: "a=b=c"},
			[]string{"TF_VAR_name", "TF_VAR_token"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ReadVariableEnvironment(tt.entries))
			assert.Equal(t, tt.keys, ReadVariableEnvironmentKeys(tt.entries))
		})
	}
}
