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
	"maps"
	"reflect"
	"slices"
)

// PlanChangesEquivalent ignores state context and genuine no-ops. Configuration,
// variables, checks, drift and other metadata must still match conservatively.
func PlanChangesEquivalent(original, replacement json.RawMessage) (bool, error) {
	var documents [2]map[string]any
	for index, raw := range []json.RawMessage{original, replacement} {
		document, err := decodePlanForComparison(raw, index)
		if err != nil {
			return false, err
		}
		resources, err := actionablePlanResources(document["resource_changes"])
		if err != nil {
			return false, err
		}
		outputs, err := actionablePlanOutputs(document["output_changes"])
		if err != nil {
			return false, err
		}

		document["resource_changes"] = resources
		document["output_changes"] = outputs
		delete(document, "prior_state")
		document["planned_values"] = map[string]any{}
		documents[index] = document
	}
	return reflect.DeepEqual(documents[0], documents[1]), nil
}

func actionablePlanResources(value any) (map[string]any, error) {
	result := make(map[string]any)
	if value == nil {
		return result, nil
	}
	entries, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("invalid resource changes")
	}
	for _, entry := range entries {
		resource, ok := entry.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid resource change")
		}
		address, ok := resource["address"].(string)
		if !ok || address == "" {
			return nil, fmt.Errorf("resource change has no address")
		}
		if _, exists := result[address]; exists {
			return nil, fmt.Errorf("duplicate resource change %q", address)
		}
		unchanged, err := unchangedPlanChange(resource["change"])
		if err != nil {
			return nil, err
		}
		if !unchanged || resource["previous_address"] != nil {
			result[address] = resource
		}
	}
	return result, nil
}

func actionablePlanOutputs(value any) (map[string]any, error) {
	result := make(map[string]any)
	if value == nil {
		return result, nil
	}
	outputs, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid output changes")
	}
	for _, name := range slices.Sorted(maps.Keys(outputs)) {
		change := outputs[name]
		unchanged, err := unchangedPlanChange(change)
		if err != nil {
			return nil, err
		}
		if !unchanged {
			result[name] = change
		}
	}
	return result, nil
}

func unchangedPlanChange(value any) (bool, error) {
	change, ok := value.(map[string]any)
	if !ok {
		return false, fmt.Errorf("invalid plan change")
	}
	actions, ok := change["actions"].([]any)
	if !ok || len(actions) == 0 {
		return false, fmt.Errorf("plan change has no actions")
	}
	unknown := change["after_unknown"]
	unknownValues, unknownObject := unknown.(map[string]any)
	known := unknown == nil || unknown == false || (unknownObject && len(unknownValues) == 0)
	return len(actions) == 1 && actions[0] == "no-op" && change["importing"] == nil && known &&
		reflect.DeepEqual(change["before"], change["after"]) &&
		reflect.DeepEqual(change["before_sensitive"], change["after_sensitive"]), nil
}
