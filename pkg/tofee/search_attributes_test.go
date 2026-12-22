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
	"testing"

	"github.com/stretchr/testify/assert"
	"go.temporal.io/sdk/temporal"
)

func TestPlanSearchAttributeValues(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"apply", "destroy", "refresh-only"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			attributes := PlanSearchAttributes(mode, "revision", "staging")
			for _, tt := range []struct {
				key   AttributeName
				value string
			}{
				{SA_PLAN_MODE, mode}, {SA_REVISION_ID, "revision"}, {SA_PLAN_WORKSPACE, "staging"}, {SA_PHASE, PhasePlanning.String()},
			} {
				got, exists := attributes.GetKeyword(temporal.NewSearchAttributeKeyKeyword(tt.key.String()))
				assert.True(t, exists)
				assert.Equal(t, tt.value, got)
			}
		})
	}
}
