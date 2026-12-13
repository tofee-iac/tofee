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

package tofee

import (
	"encoding/json"
	"fmt"
	"uuid"

	"github.com/tofee-iac/tofee/pkg/tofu"
)

type DriftData struct {
	HasChanges      bool              `json:"hasChanges"`
	PlanID          string            `json:"planId"`
	OutputChanges   map[string]string `json:"outputChanges,omitempty"`
	ResourceChanges map[string]string `json:"resourceChanges,omitempty"`
	RevisionID      *uuid.UUID        `json:"revisionId"`
	WorkspaceID     string            `json:"workspaceId"`
	WorkspaceName   string            `json:"workspace"`
}

func (d *DriftData) SetChanges(events tofu.UIEvents) error {
	d.ResourceChanges = make(map[string]string)
	d.OutputChanges = make(map[string]string)

	for _, event := range events {
		if event.Type == tofu.MessagePlannedChange && event.Change != nil {
			change := event.Change
			if change.Action != "" && change.Action != tofu.ActionNoOp {
				d.ResourceChanges[change.Resource.Address] = change.Action
			}
		}

		if event.Type == tofu.MessageOutputs && len(event.Outputs) > 0 {
			var outputs map[string]struct {
				Action string `json:"action"`
			}
			if err := json.Unmarshal(event.Outputs, &outputs); err != nil {
				return fmt.Errorf("decode drift output changes: %w", err)
			}

			for name, output := range outputs {
				if output.Action != "" && output.Action != tofu.ActionNoOp {
					d.OutputChanges[name] = output.Action
				}
			}
		}
	}

	return nil
}
