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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStateAddresses(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, data string
		want       []string
		invalid    bool
		managed    bool
	}{
		{name: testEmptyCase, want: []string{}},
		{
			name: "addresses sorted and deduplicated", data: testStateDocument, managed: true,
			want: []string{`aws_s3_bucket.example["east"]`, "data.aws_region.current", "module.network.terraform_data.node[0]"},
		},
		{
			name: "data only", data: `{"version":4,"resources":[{"mode":"data","type":"aws_region","name":"current","instances":[{}]}]}`,
			want: []string{"data.aws_region.current"},
		},
		{name: "malformed", data: `{`, invalid: true},
		{name: "unsupported version", data: `{"version":99}`, invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := StateAddresses([]byte(tt.data))
			managed, guardErr := HasManagedResources([]byte(tt.data))
			if tt.invalid {
				assert.Error(t, err)
				assert.Error(t, guardErr)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.want, got)
				assert.NoError(t, guardErr)
				assert.Equal(t, tt.managed, managed)
			}
		})
	}
}

func TestStateInstanceAddress(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, mode, key, want string
		invalid               bool
	}{
		{"template escaping", ResourceModeManaged, `"${name}%{if}"`, `terraform_data.test["$${name}%%{if}"]`, false},
		{"numeric index", ResourceModeManaged, `2`, `terraform_data.test[2]`, false},
		{"data mode", ResourceModeData, "", "data.terraform_data.test", false},
		{"unknown mode", "unsupported", "", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := stateInstanceAddress("", tt.mode, "terraform_data", "test", json.RawMessage(tt.key))
			if tt.invalid {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
		})
	}
}
