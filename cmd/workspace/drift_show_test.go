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

package workspace

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	"sigs.k8s.io/yaml"
)

func TestDriftPolicyOutput(t *testing.T) {
	t.Parallel()
	for _, format := range []tofu.UIOutput{tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML} {
		for _, enabled := range []bool{false, true} {
			name := string(format) + " disabled"
			if enabled {
				name = string(format) + " enabled"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				result := driftPolicyOutput{Enabled: enabled}
				if enabled {
					result.Policy = &workflows.DriftPolicy{
						Schedule: "@daily", Jitter: time.Second,
						WorkspaceName: testSelectedWorkspace, Mode: string(workflows.DriftModeNotify), NotifyTargets: []string{"notify.noop"},
						HeartbeatTimeout: 30 * time.Second,
					}
				}
				var output bytes.Buffer
				require.NoError(t, result.Render(&output, format))
				if format == tofu.OutputTable {
					if enabled {
						assert.Contains(t, output.String(), "HEARTBEAT TIMEOUT")
						assert.Contains(t, output.String(), "30s")
						assert.Contains(t, output.String(), "notify.noop")
					} else {
						assert.Contains(t, output.String(), "disabled")
					}
					return
				}
				data := output.Bytes()
				var err error
				if format == tofu.OutputYAML {
					data, err = yaml.YAMLToJSON(data)
					require.NoError(t, err)
				}
				var got driftPolicyOutput
				require.NoError(t, json.Unmarshal(data, &got))
				assert.Equal(t, result, got)
			})
		}
	}
}
