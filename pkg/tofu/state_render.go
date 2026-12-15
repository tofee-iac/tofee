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

	"sigs.k8s.io/yaml"
)

func RenderState(
	writer io.Writer,
	data []byte,
	format UIOutput,
	showSensitive bool,
) error {
	if len(data) == 0 {
		if format == OutputTable {
			_, err := fmt.Fprintln(writer, "No state recorded.")
			return err
		}
		data = []byte("null")
	}

	switch format {
	case OutputTable:
		return renderStateTable(writer, data, showSensitive)

	case OutputJSON:
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(json.RawMessage(data))

	case OutputYAML:
		encoded, err := yaml.JSONToYAML(data)
		if err != nil {
			return fmt.Errorf("encode state as YAML: %w", err)
		}
		_, err = writer.Write(encoded)
		return err

	default:
		return fmt.Errorf("unsupported output format: %q", format)
	}
}

func renderStateTable(writer io.Writer, data []byte, showSensitive bool) error {
	addresses, err := StateAddresses(data)
	if err != nil {
		return err
	}

	var state TFState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("decode state: %w", err)
	}

	table := []byte("RESOURCE\n")
	if len(addresses) == 0 {
		table = []byte("No resources found.\n")
	}
	for _, address := range addresses {
		table = fmt.Appendf(table, "%s\n", address)
	}

	if err := writeUITable(writer, table); err != nil {
		return err
	}

	if len(state.Outputs) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(writer, "\nOutputs:"); err != nil {
		return err
	}

	return state.Outputs.Render(writer, OutputTable, "", showSensitive)
}
