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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportAdapter(t *testing.T) {
	for _, tt := range []struct {
		name, summary string
		invalid       bool
	}{
		{name: testSuccessCase},
		{name: "already managed by Tofu", summary: "Resource already managed by OpenTofu", invalid: true},
		{name: "already managed by Terraform", summary: "Resource already managed by Terraform", invalid: true},
		{name: "invalid address", summary: "Invalid address", invalid: true},
		{name: testTransientCase, summary: testTransientDiagnostic},
	} {
		t.Run(tt.name, func(t *testing.T) {
			adapter, dir, record := mutationFixture(t, tt.summary)
			input := ImportInput{Address: "aws_s3_bucket.example", ID: "bucket-id"}
			events, err := adapter.Import(t.Context(), "test", dir, &input, 0, nil, nil)
			if tt.summary == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Equal(t, tt.invalid, IsNotRetryable(err))
			}
			if tt.invalid {
				assert.ErrorIs(t, err, ErrInvalidImportCommand)
			}
			require.Len(t, events, 1)
			args, _ := readCommandRecord(t, record)
			assert.Equal(t, append([]string{FlagChdir, dir}, []string{
				OperationImport, FlagJSON, testImmediateLockFlag, input.Address,
				input.ID,
			}...), args)
		})
	}
}
