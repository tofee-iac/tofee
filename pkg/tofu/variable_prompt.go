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
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// VariablePrompt contains declaration metadata only, never a variable value.
type VariablePrompt struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Sensitive   bool   `json:"sensitive"`
	Ephemeral   bool   `json:"ephemeral,omitempty"`
}

func (events UIEvents) VariablePrompt(name string) VariablePrompt {
	for _, event := range events {
		if event.Variable != nil && event.Variable.Name == name {
			return *event.Variable
		}
	}
	// Old workers and unavailable metadata must not cause secrets to be echoed.
	return VariablePrompt{Name: name, Sensitive: true}
}

func (t *Tofu) withVariablePrompts(
	ctx context.Context,
	workspaceName, workingDir string,
	events UIEvents,
) (UIEvents, error) {
	names := events.MissingVariables()
	if len(names) == 0 {
		return events, nil
	}
	variables, err := t.variablePrompts(ctx, workspaceName, workingDir)
	for index := range events {
		missing := (UIEvents{events[index]}).MissingVariables()
		if len(missing) != 1 {
			continue
		}
		name := missing[0]
		prompt := VariablePrompt{Name: name, Sensitive: true}
		if variable, found := variables[name]; found {
			prompt = variable
			prompt.Name = name
		}
		events[index].Variable = &prompt
	}
	return events, err
}

func (t *Tofu) variablePrompts(
	ctx context.Context,
	workspaceName, workingDir string,
) (map[string]VariablePrompt, error) {
	// Single-module inspection needs neither providers nor initialised modules.
	// Capture privately: the full document can contain unrelated configuration values.
	output, err := t.tofuCmd(ctx, workspaceName, nil, nil,
		FlagChdir, workingDir, "show", FlagJSON, "-module=.",
	)
	if err != nil {
		return nil, fmt.Errorf("read variable prompt metadata: %w", err)
	}
	var configuration struct {
		RootModule struct {
			Variables map[string]VariablePrompt `json:"variables"`
		} `json:"root_module"`
	}
	if err := json.Unmarshal(output.Stdout.Bytes(), &configuration); err != nil {
		return nil, fmt.Errorf("decode variable prompt metadata: %w", err)
	}
	if configuration.RootModule.Variables == nil {
		return nil, errors.New("module inspection returned no variable prompt metadata")
	}
	return configuration.RootModule.Variables, nil
}
