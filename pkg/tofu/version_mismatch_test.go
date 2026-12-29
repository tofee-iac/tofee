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
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPlanReadSummary   = "Failed to read plan from plan file"
	testPlanVersionDetail = "Cannot read the plan from the given plan file: plan file was created by OpenTofu or Terraform " +
		"1.13.13, but this is 1.13.14; plan files cannot be transferred between different versions of OpenTofu / Terraform."
)

func TestClassifyPlanVersionMismatch(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, summary, detail, severity string
		want                            bool
	}{
		{name: "OpenTofu", summary: testPlanReadSummary, detail: testPlanVersionDetail, want: true},
		{
			name: "Terraform", summary: testPlanReadSummary,
			detail: "plan file was created by Terraform 1.9.0; plan files cannot be transferred between different Terraform versions", want: true,
		},
		{name: "unreadable file", summary: testPlanReadSummary, detail: "permission denied"},
		{name: "corrupt file", summary: testPlanReadSummary, detail: "unsupported plan file format"},
		{name: "incomplete mismatch", summary: testPlanReadSummary, detail: "plan file was created by an unknown program"},
		{name: "wrong summary", summary: "Provider unavailable", detail: testPlanVersionDetail},
		{name: "warning", summary: testPlanReadSummary, detail: testPlanVersionDetail, severity: DiagnosticSeverityWarning},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			severity := tt.severity
			if severity == "" {
				severity = DiagnosticSeverityError
			}
			events := UIEvents{diagnosticEvent(t, Diagnostic{Severity: severity, Summary: tt.summary, Detail: tt.detail})}
			cause := errors.New("command failed")
			got := classifyApplyFailure(events, cause)
			assert.ErrorIs(t, got, cause)
			assert.Equal(t, tt.want, errors.Is(got, ErrPlanVersionMismatch))
			assert.Equal(t, tt.want, IsNotRetryable(fmt.Errorf("adapter: %w", got)))
			assert.NoError(t, classifyApplyFailure(events, nil))
		})
	}
}

func TestApplyClassifiesVersionMismatch(t *testing.T) {
	for _, saved := range []bool{true, false} {
		t.Run(fmt.Sprintf("saved=%t", saved), func(t *testing.T) {
			fakeTofu(t)
			diagnostic := diagnosticEvent(t, Diagnostic{
				Severity: DiagnosticSeverityError, Summary: testPlanReadSummary, Detail: testPlanVersionDetail,
			})
			t.Setenv("TOFEE_TEST_EXIT", "1")
			t.Setenv("TOFEE_TEST_STDOUT", fmt.Sprintf(`{"type":"diagnostic","diagnostic":%s}`, diagnostic.Diagnostic))
			adapter, err := New("http://backend", "")
			require.NoError(t, err)
			planFile := ""
			if saved {
				planFile = PlanFile
			}
			events, err := adapter.Apply(t.Context(), "default", t.TempDir(), planFile, false, nil, 0, nil, nil)
			require.Error(t, err)
			assert.Equal(t, saved, errors.Is(err, ErrPlanVersionMismatch))
			require.Len(t, events.ErrorDiagnostics(), 1)
			assert.True(t, strings.Contains(events.ErrorDiagnostics()[0].Detail, "1.13.13"))
		})
	}
}
