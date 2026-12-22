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

package activities

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/sdk/mocks"
	"go.temporal.io/sdk/temporal"
)

func TestRetryUnlock(t *testing.T) {
	for _, tt := range []struct {
		name         string
		attempt      int32
		lock, output string
		invalid      bool
	}{
		{name: "first attempt does not query lock", attempt: 1},
		{name: "no existing lock", attempt: 2},
		{name: "recover existing lock", attempt: 2, lock: "owner", output: `{"type":"outputs"}`},
		{
			name: "ownership changed", attempt: 2, lock: "owner", invalid: true,
			output: `{"type":"diagnostic","diagnostic":{"severity":"error",
	"summary":"Failed to unlock state: Unexpected HTTP response code 409"}}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code := "0"
			if tt.invalid {
				code = "1"
			}
			instance := activityCommandFixture(t, tt.output, code)
			c := mocks.NewClient(t)
			if tt.attempt > 1 {
				value := mocks.NewEncodedValue(t)
				value.On("Get", mock.Anything).Run(func(args mock.Arguments) { *args.Get(0).(*string) = tt.lock }).Return(nil).Once()
				c.On("QueryWorkflow", mock.Anything, testActivityWorkspaceID, "", GetLockIDQuery).Return(value, nil).Once()
			}
			env := activityEnvironment(c, tt.attempt)
			run := func(ctx context.Context) error {
				var stdout, stderr bytes.Buffer
				return instance.unlock(ctx, testActivityWorkspaceID, t.TempDir(), &commandOutput{Stdout: &stdout, Stderr: &stderr})
			}
			env.RegisterActivity(run)
			_, err := env.ExecuteActivity(run)
			if tt.invalid {
				var failure *temporal.ApplicationError
				require.ErrorAs(t, err, &failure)
				assert.Equal(t, tofee.TypeInvalidLockID, failure.Type())
				assert.True(t, failure.NonRetryable())
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
