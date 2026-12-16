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
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
)

type planDetails struct {
	FormatVersion   string                     `json:"format_version"`
	ResourceChanges []planResourceChange       `json:"resource_changes"`
	ResourceDrift   []planResourceChange       `json:"resource_drift"`
	OutputChanges   map[string]planValueChange `json:"output_changes"`
}

type planResourceChange struct {
	Address         string          `json:"address"`
	PreviousAddress string          `json:"previous_address"`
	Mode            string          `json:"mode"`
	Type            string          `json:"type"`
	Name            string          `json:"name"`
	Change          planValueChange `json:"change"`
}

type planValueChange struct {
	Actions         []string `json:"actions"`
	Before          any      `json:"before"`
	After           any      `json:"after"`
	AfterUnknown    any      `json:"after_unknown"`
	BeforeSensitive any      `json:"before_sensitive"`
	AfterSensitive  any      `json:"after_sensitive"`
	ReplacePaths    [][]any  `json:"replace_paths"`
}

type planPlaceholder string

func (r *UIResult) renderPlanDetails(writer io.Writer) error {
	var details planDetails
	decoder := json.NewDecoder(bytes.NewReader(r.Details))
	decoder.UseNumber()
	if err := decoder.Decode(&details); err != nil {
		return fmt.Errorf("decode plan details: %w", err)
	}
	if strings.SplitN(details.FormatVersion, ".", 2)[0] != "1" {
		return fmt.Errorf("unsupported plan JSON format: %q", details.FormatVersion)
	}

	var output strings.Builder
	if r.RefreshOnly {
		fmt.Fprintln(&output, "Refresh-only plan: update recorded state and outputs. No infrastructure changes.")
		for index := range details.ResourceDrift {
			resource := &details.ResourceDrift[index]
			fmt.Fprintf(&output, "\n# %s has changed outside OpenTofu\n", resource.Address)
			renderPlanResource(&output, resource)
		}
	} else {
		renderPlanResources(&output, details.ResourceChanges)
	}
	renderPlanOutputs(&output, details.OutputChanges)
	if r.PlanID != "" {
		fmt.Fprintf(&output, "\nPlan ID: %s\n", r.PlanID)
	}
	_, err := io.WriteString(writer, output.String())
	return err
}

func renderPlanResources(output *strings.Builder, resources []planResourceChange) {
	var add, change, remove int
	for index := range resources {
		resource := &resources[index]
		symbol, description := planAction(resource.Change.Actions)
		if symbol == "" && resource.PreviousAddress == "" {
			continue
		}
		if resource.Mode == ResourceModeManaged {
			for _, action := range resource.Change.Actions {
				switch action {
				case ActionCreate:
					add++
				case ActionUpdate:
					change++
				case ActionDelete:
					remove++
				}
			}
		}
		fmt.Fprintf(output, "\n# %s %s\n", resource.Address, description)
		if resource.PreviousAddress != "" {
			fmt.Fprintf(output, "# moved from %s\n", resource.PreviousAddress)
		}
		renderPlanResource(output, resource)
	}
	fmt.Fprintf(output, "\nPlan: %d to add, %d to change, %d to destroy.\n", add, change, remove)
}

func renderPlanResource(output *strings.Builder, resource *planResourceChange) {
	symbol, _ := planAction(resource.Change.Actions)
	block := "resource"
	if resource.Mode == ResourceModeData {
		block = ResourceModeData
	}
	fmt.Fprintf(output, "%s %s %q %q {\n", symbol, block, resource.Type, resource.Name)
	renderPlanAttributes(output, &resource.Change)
	fmt.Fprintln(output, "}")
}

func renderPlanOutputs(output *strings.Builder, changes map[string]planValueChange) {
	var outputs strings.Builder
	for _, name := range slices.Sorted(maps.Keys(changes)) {
		change := changes[name]
		symbol, _ := planAction(change.Actions)
		if symbol == "" {
			continue
		}
		fmt.Fprintf(&outputs, "  %s %s = %s\n", symbol, name, planChangeText(&change))
	}
	if outputs.Len() > 0 {
		fmt.Fprintln(output, "\nChanges to Outputs:")
		output.WriteString(outputs.String())
	}
}

func planAction(actions []string) (symbol, description string) {
	switch strings.Join(actions, ",") {
	case ActionCreate:
		return "+", "will be created"
	case ActionUpdate:
		return "~", "will be updated in-place"
	case ActionDelete:
		return "-", "will be destroyed"
	case "delete,create":
		return "-/+", "must be replaced"
	case "create,delete":
		return "+/-", "must be replaced"
	case ActionRead:
		return "<=", "will be read during apply"
	case ActionForget:
		return "-", "will be removed from state without being destroyed"
	case "create,forget":
		return "+/-", "will be replaced without destroying the previous object"
	default:
		return "", "has no attribute changes"
	}
}

func renderPlanAttributes(output *strings.Builder, change *planValueChange) {
	before, _ := change.Before.(map[string]any)
	after, _ := change.After.(map[string]any)
	beforeDisplay, _ := visiblePlanValue(change.Before, nil, change.BeforeSensitive).(map[string]any)
	afterDisplay, _ := visiblePlanValue(change.After, change.AfterUnknown, change.AfterSensitive).(map[string]any)

	names := make(map[string]struct{})
	for _, values := range []map[string]any{before, after, beforeDisplay, afterDisplay} {
		for name := range values {
			names[name] = struct{}{}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		oldValue, newValue := beforeDisplay[name], afterDisplay[name]
		if reflect.DeepEqual(before[name], after[name]) && reflect.DeepEqual(oldValue, newValue) {
			continue
		}
		symbol := "~"
		text := formatPlanValue(oldValue) + " -> " + formatPlanValue(newValue)
		if oldValue == nil {
			symbol = "+"
			text = formatPlanValue(newValue)
		} else if newValue == nil {
			symbol = "-"
		}
		for _, path := range change.ReplacePaths {
			if len(path) > 0 && path[0] == name {
				text += " # forces replacement"
				break
			}
		}
		fmt.Fprintf(output, "  %s %s = %s\n", symbol, name, text)
	}
}

func planChangeText(change *planValueChange) string {
	before := formatPlanValue(visiblePlanValue(change.Before, nil, change.BeforeSensitive))
	after := formatPlanValue(visiblePlanValue(change.After, change.AfterUnknown, change.AfterSensitive))
	switch strings.Join(change.Actions, ",") {
	case ActionCreate, ActionRead:
		return after
	default:
		return before + " -> " + after
	}
}

func formatPlanValue(value any) string {
	if placeholder, ok := value.(planPlaceholder); ok {
		return string(placeholder)
	}
	// These values originate from decoded JSON and are JSON-encodable.
	data, _ := json.Marshal(value)
	return string(data)
}

func visiblePlanValue(value, unknown, sensitive any) any {
	if sensitive == true {
		return planPlaceholder("(sensitive value)")
	}
	if unknown == true {
		return planPlaceholder("(known after apply)")
	}
	values, valueIsObject := value.(map[string]any)
	unknowns, unknownIsObject := unknown.(map[string]any)
	sensitivities, sensitiveIsObject := sensitive.(map[string]any)
	if valueIsObject || unknownIsObject || sensitiveIsObject {
		result := make(map[string]any)
		for _, object := range []map[string]any{values, unknowns, sensitivities} {
			for key := range object {
				result[key] = visiblePlanValue(values[key], unknowns[key], sensitivities[key])
			}
		}
		return result
	}
	items, valueIsArray := value.([]any)
	unknownItems, unknownIsArray := unknown.([]any)
	sensitiveItems, sensitiveIsArray := sensitive.([]any)
	if valueIsArray || unknownIsArray || sensitiveIsArray {
		result := make([]any, max(len(items), len(unknownItems), len(sensitiveItems)))
		for index := range result {
			result[index] = visiblePlanValue(planItem(items, index), planItem(unknownItems, index), planItem(sensitiveItems, index))
		}
		return result
	}
	return value
}

func planItem(values []any, index int) any {
	if index < len(values) {
		return values[index]
	}
	return nil
}
