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
)

func StateInstance(data []byte, address string) (json.RawMessage, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("resource instance %q not found", address)
	}

	var state TFState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	if state.Version != StateFormatVersion {
		return nil, fmt.Errorf("unsupported state version: %d", state.Version)
	}

	for _, resource := range state.Resources {
		for _, instance := range resource.Instances {
			if instance.Deposed != "" {
				continue
			}

			candidate, err := stateInstanceAddress(
				resource.Module,
				resource.Mode,
				resource.Type,
				resource.Name,
				instance.IndexKey,
			)
			if err != nil {
				return nil, err
			}

			if candidate == address {
				return instance.raw, nil
			}
		}
	}

	return nil, fmt.Errorf("resource instance %q not found", address)
}
