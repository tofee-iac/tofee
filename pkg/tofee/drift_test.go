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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tofee-iac/tofee/pkg/tofu"
)

func TestDriftChanges(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name               string
		events             tofu.UIEvents
		resources, outputs map[string]string
		failed             bool
	}{
		{name: "no changes", resources: map[string]string{}, outputs: map[string]string{}},
		{name: "resource and output changes", events: tofu.UIEvents{
			{Type: tofu.MessagePlannedChange, Change: &tofu.ResourceChange{
				Resource: tofu.ResourceAddress{Address: "aws_s3_bucket.example"},
				Action:   tofu.ActionCreate,
			}},
			{Type: tofu.MessagePlannedChange, Change: &tofu.ResourceChange{
				Resource: tofu.ResourceAddress{Address: "terraform_data.unchanged"},
				Action:   tofu.ActionNoOp,
			}},
			{Type: tofu.MessageOutputs, Outputs: json.RawMessage(`{"name":{"action":"update"},"unchanged":{"action":"noop"}}`)},
		}, resources: map[string]string{"aws_s3_bucket.example": tofu.ActionCreate}, outputs: map[string]string{"name": tofu.ActionUpdate}},
		{name: "malformed outputs", events: tofu.UIEvents{{Type: tofu.MessageOutputs, Outputs: json.RawMessage(`{`)}}, failed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := &DriftData{ResourceChanges: map[string]string{"old": "old"}}
			err := data.SetChanges(tt.events)
			assert.Equal(t, tt.failed, err != nil)
			if !tt.failed {
				assert.Equal(t, tt.resources, data.ResourceChanges)
				assert.Equal(t, tt.outputs, data.OutputChanges)
			}
		})
	}
}
