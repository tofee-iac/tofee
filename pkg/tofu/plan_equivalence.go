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
	"reflect"
	"strings"
)

func PlansEquivalent(original, replacement json.RawMessage) (bool, error) {
	var documents [2]map[string]any
	for index, raw := range []json.RawMessage{original, replacement} {
		var err error
		documents[index], err = decodePlanForComparison(raw, index)
		if err != nil {
			return false, err
		}
	}
	return reflect.DeepEqual(documents[0], documents[1]), nil
}

func decodePlanForComparison(raw json.RawMessage, index int) (map[string]any, error) {
	if !json.Valid(raw) {
		return nil, fmt.Errorf("plan %d has invalid comparison data", index)
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var document map[string]any
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("decode plan %d for comparison: %w", index, err)
	}

	version, validVersion := document["format_version"].(string)
	_, validValues := document["planned_values"].(map[string]any)
	if !validVersion || !strings.HasPrefix(version, "1.") || !validValues {
		return nil, fmt.Errorf("plan %d has incomplete comparison data", index)
	}

	delete(document, "terraform_version")
	delete(document, "timestamp")
	return document, nil
}
