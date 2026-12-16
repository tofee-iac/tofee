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
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	FlagVar                   = "-var"
	FlagVarFile               = "-var-file"
	VariableEnvironmentPrefix = "TF_VAR_"
	VariableInputDirectory    = "tofee-vars"
)

type VariableInput struct {
	Value    string `json:"value,omitempty"`
	FileName string `json:"fileName,omitempty"`
	Contents []byte `json:"contents,omitempty"`
}

type VariableInputs []VariableInput

func (inputs VariableInputs) Args(workingDir string) ([]string, error) {
	args := make([]string, 0, len(inputs)*2)

	for index, input := range inputs {
		if input.FileName == "" {
			args = append(args, FlagVar, input.Value)
			continue
		}

		dir := filepath.Join(workingDir, DataDirectory, VariableInputDirectory)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create variable input directory: %w", err)
		}

		extension := ".tfvars"
		if strings.HasSuffix(input.FileName, ".json") {
			extension = ".tfvars.json"
		}

		path := filepath.Join(dir, fmt.Sprintf("%d%s", index, extension))
		if err := os.WriteFile(path, input.Contents, 0o600); err != nil {
			return nil, fmt.Errorf("write variable input file: %w", err)
		}

		args = append(args, FlagVarFile, path)
	}

	return args, nil
}

func (t *Tofu) WithVariableEnvironment(environment map[string]string) *Tofu {
	scoped := *t
	scoped.variableEnvironment = environment
	return &scoped
}

func ReadVariableEnvironment(environ []string) map[string]string {
	values := make(map[string]string)

	for _, entry := range environ {
		name, value, found := strings.Cut(entry, "=")
		if !found || !strings.HasPrefix(name, VariableEnvironmentPrefix) {
			continue
		}

		name = strings.TrimPrefix(name, VariableEnvironmentPrefix)
		if name != "" {
			values[name] = value
		}
	}

	return values
}

func ReadVariableEnvironmentKeys(environ []string) []string {
	e := make([]string, 0)

	for k := range ReadVariableEnvironment(environ) {
		e = append(e, fmt.Sprintf("%s%s", VariableEnvironmentPrefix, k))
	}

	slices.Sort(e)

	return e
}
