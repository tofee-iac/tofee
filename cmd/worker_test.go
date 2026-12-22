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

package cmd

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.temporal.io/sdk/workflow"
)

func TestWorkerDeploymentOptions(t *testing.T) {
	previous := GitCommit
	GitCommit = "test-build"
	t.Cleanup(func() { GitCommit = previous })
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			got := getDeploymentOptions(enabled, &workerCmdOpts{DeploymentName: "tofee-test"})
			assert.Equal(t, enabled, got.UseVersioning)
			if enabled {
				assert.Equal(t, workflow.VersioningBehaviorPinned, got.DefaultVersioningBehavior)
				assert.Equal(t, "test-build", got.Version.BuildID)
				assert.Equal(t, "tofee-test", got.Version.DeploymentName)
			} else {
				assert.Empty(t, got.Version.BuildID)
				assert.Empty(t, got.Version.DeploymentName)
			}
		})
	}
}
