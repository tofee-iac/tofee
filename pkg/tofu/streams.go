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

import "encoding/json"

type StreamEvent struct {
	Stage      string          `json:"stage"`
	Stream     string          `json:"stream"`
	ActivityID string          `json:"activityId"`
	Attempt    int32           `json:"attempt"`
	Event      json.RawMessage `json:"event,omitempty"`
	Text       string          `json:"text,omitempty"`
	End        bool            `json:"end,omitempty"`
}

func StreamTopic(updateID string) string {
	return "operation:" + updateID
}
