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
	"fmt"
	"testing"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
)

func TestDriftCommandErrors(t *testing.T) {
	for _, tt := range []struct {
		name    string
		cause   error
		message string
	}{
		{"transport", fmt.Errorf("transport unavailable"), "Unable to configure"},
		{"application", temporal.NewApplicationError("policy is invalid", "InvalidPolicy"), "policy is invalid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var fatal gh.FatalError
			err := driftCommandError("Unable to configure", tt.cause)
			require.ErrorAs(t, err, &fatal)
			assert.Equal(t, tt.message, fatal.Msg)
			assert.ErrorIs(t, err, tt.cause)
		})
	}
}
