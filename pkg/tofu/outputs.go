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
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"sigs.k8s.io/yaml"
)

type OutputValue struct {
	Sensitive bool            `json:"sensitive"`
	Type      json.RawMessage `json:"type"`
	Value     json.RawMessage `json:"value"`
}

type Outputs map[string]OutputValue

func (o Outputs) Render(writer io.Writer, format UIOutput, name string, showSensitive bool) error {
	selected := o
	var result any = o

	if name != "" {
		value, exists := o[name]
		if !exists {
			return fmt.Errorf("output %q not found", name)
		}

		selected = Outputs{name: value}
		result = value.Value
	}

	switch format {
	case OutputTable:
		return selected.renderTable(writer, showSensitive)

	case OutputJSON:
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(result)

	case OutputYAML:
		data, err := yaml.Marshal(result)
		if err != nil {
			return fmt.Errorf("encode outputs: %w", err)
		}

		_, err = writer.Write(data)
		return err

	default:
		return fmt.Errorf("unsupported output format: %q", format)
	}
}

func (v OutputValue) displayValue() string {
	if v.Sensitive {
		return "(sensitive value)"
	}
	if len(v.Value) == 0 {
		return "(unknown)"
	}

	if v.Value[0] == '"' {
		var text string
		if err := json.Unmarshal(v.Value, &text); err == nil {
			return text
		}
	}

	// Numbers, booleans, null, collections and objects remain JSON.
	return string(v.Value)
}

func (o Outputs) renderTable(writer io.Writer, showSensitive bool) error {
	if len(o) == 0 {
		_, err := fmt.Fprintln(writer, "No outputs found.")
		return err
	}

	names := make([]string, 0, len(o))
	for name := range o {
		names = append(names, name)
	}
	slices.Sort(names)

	data := []byte("NAME\tVALUE\n")

	for _, name := range names {
		value := o[name]

		if showSensitive {
			value.Sensitive = false
		}

		data = fmt.Appendf(data, "%s\t%s\n", name, value.displayValue())
	}

	return writeUITable(writer, data)
}
