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

import "time"

const (
	DriftAlertDetected = "io.tofee.drift.detected"
	DriftAlertFixed    = "io.tofee.drift.fixed"
)

type DriftAlert struct {
	ID            string    `json:"id"`
	Type          string    `json:"type"`
	Time          time.Time `json:"time"`
	WorkflowID    string    `json:"workflowId"`
	PlanID        string    `json:"planId,omitempty"`
	PolicyVersion string    `json:"policyVersion"`
	HasChanges    bool      `json:"hasChanges"`
	Added         int       `json:"added"`
	Changed       int       `json:"changed"`
	Removed       int       `json:"removed"`
}
