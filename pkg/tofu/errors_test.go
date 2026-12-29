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
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testInvalidAddress = "Invalid address"

const (
	testVariableName    = "name"
	testEmptyCase       = "empty"
	testSecretOutput    = "secret"
	testResourceAddress = "resource.name"
)

func diagnosticEvent(t *testing.T, diagnostic Diagnostic) UIEvent {
	t.Helper()
	data, err := json.Marshal(diagnostic)
	require.NoError(t, err)
	return UIEvent{Type: MessageDiagnostic, Diagnostic: data}
}

func TestErrorDiagnostics(t *testing.T) {
	t.Parallel()
	want := Diagnostic{Severity: DiagnosticSeverityError, Summary: testInvalidAddress, Detail: "Use an instance address."}
	unrelated := diagnosticEvent(t, want)
	unrelated.Type = MessageOutputs
	for _, tt := range []struct {
		name   string
		events UIEvents
		want   []Diagnostic
	}{
		{testEmptyCase, nil, nil},
		{"filters malformed, warnings and unrelated events", UIEvents{
			{Type: MessageDiagnostic, Diagnostic: json.RawMessage(`{`)},
			{Type: MessageDiagnostic, Diagnostic: json.RawMessage(`null`)},
			diagnosticEvent(t, Diagnostic{Severity: DiagnosticSeverityWarning, Summary: "Deprecated argument"}),
			unrelated, diagnosticEvent(t, want),
		}, []Diagnostic{want}},
	} {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.Equal(t, tt.want, tt.events.ErrorDiagnostics()) })
	}
}

func TestDiagnosticClassifications(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name           string
		classify       func(UIEvents, error) error
		classification error
		summaries      []string
	}{
		{"configuration", classifyConfigurationFailure, ErrInvalidConfiguration, []string{
			"Reference to undeclared resource", "Invalid resource type", "Variables not allowed", DiagnosticMissingVariable,
		}},
		{"import", classifyImportFailure, ErrInvalidImportCommand, []string{
			testInvalidAddress, "Invalid target resource address", "No OpenTofu configuration files", "No Terraform configuration files",
			"Import to non-existent module", "Resource already managed by OpenTofu", "Resource already managed by Terraform",
		}},
		{"state removal", classifyStateRemoveFailure, ErrInvalidStateAddress, []string{testInvalidAddress, "Invalid target address"}},
		{"saved plan", classifyApplyFailure, ErrStalePlan, []string{"Saved plan is stale", "Saved plan does not match the given state"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cause := errors.New("command exited unsuccessfully")
			for _, summary := range tt.summaries {
				t.Run(summary, func(t *testing.T) {
					events := UIEvents{diagnosticEvent(t, Diagnostic{Severity: DiagnosticSeverityError, Summary: summary})}
					got := tt.classify(events, cause)
					assert.ErrorIs(t, got, tt.classification)
					assert.ErrorIs(t, got, cause)
					assert.True(t, IsNotRetryable(fmt.Errorf("activity: %w", errors.Join(got, errors.New("decode failed")))))
					assert.NoError(t, tt.classify(events, nil))
					events[0] = diagnosticEvent(t, Diagnostic{Severity: DiagnosticSeverityWarning, Summary: summary})
					assert.Same(t, cause, tt.classify(events, cause))
				})
			}
			for _, events := range []UIEvents{
				nil,
				{{Type: MessageDiagnostic, Diagnostic: json.RawMessage(`{`)}},
				{diagnosticEvent(t, Diagnostic{Severity: DiagnosticSeverityError, Summary: testTransientDiagnostic})},
			} {
				got := tt.classify(events, cause)
				assert.Same(t, cause, got)
				assert.False(t, IsNotRetryable(got))
			}
		})
	}
}

func TestIsNotRetryable(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		cause error
		want  bool
	}{
		{"untaint", ErrInvalidUntaintCommand, true},
		{"stale", ErrStalePlan, true},
		{"plan version", ErrPlanVersionMismatch, true},
		{"import", ErrInvalidImportCommand, true},
		{"address", ErrInvalidStateAddress, true},
		{"push", ErrInvalidStatePush, true},
		{"provider", ErrInvalidProviderAddress, true},
		{"configuration", ErrInvalidConfiguration, true},
		{"nil", nil, false},
		{"transient", errors.New("connection reset"), false},
		{"same message is not a sentinel", errors.New(ErrStalePlan.Error()), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, IsNotRetryable(tt.cause))
			if tt.cause != nil {
				assert.Equal(t, tt.want, IsNotRetryable(fmt.Errorf("adapter: %w", tt.cause)))
			}
		})
	}
}

func TestClassifyUnlockFailure(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		events   UIEvents
		mismatch bool
		text     string
	}{
		{"ownership mismatch", UIEvents{diagnosticEvent(t, Diagnostic{
			Severity: DiagnosticSeverityError,
			Summary:  "Failed to unlock state: Unexpected HTTP response code 409",
		})}, true, ErrInvalidLockID.Error()},
		{"backend failure", UIEvents{diagnosticEvent(t, Diagnostic{
			Severity: DiagnosticSeverityError,
			Summary:  "Backend unavailable", Detail: testTransientDiagnostic,
		})}, false, "Backend unavailable\nConnection timed out"},
		{"no diagnostics", nil, false, "unlock state"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cause := errors.New("unlock command failed")
			got := classifyUnlockFailure(tt.events, cause)
			assert.ErrorIs(t, got, cause)
			assert.Equal(t, tt.mismatch, errors.Is(got, ErrInvalidLockID))
			assert.Contains(t, got.Error(), tt.text)
		})
	}
}

func TestMissingVariables(t *testing.T) {
	t.Parallel()
	missing := func(name string) UIEvent {
		return diagnosticEvent(t, Diagnostic{
			Severity: DiagnosticSeverityError, Summary: DiagnosticMissingVariable,
			Detail: fmt.Sprintf(`The root module input variable %q is not set, and has no default value.`, name),
		})
	}
	unrelated := diagnosticEvent(t, Diagnostic{Severity: DiagnosticSeverityError, Summary: "Unrelated configuration error"})
	for _, tt := range []struct {
		name   string
		events UIEvents
		want   []string
	}{
		{"sorted and deduplicated", UIEvents{missing("zone"), missing(testVariableName), missing("zone")}, []string{
			testVariableName,
			"zone",
		}},
		{"unrelated error first", UIEvents{unrelated, missing(testVariableName)}, nil},
		{"unrelated error last", UIEvents{missing(testVariableName), unrelated}, nil},
		{"warning ignored", UIEvents{missing(testVariableName), diagnosticEvent(t, Diagnostic{
			Severity: DiagnosticSeverityWarning, Summary: "Deprecated argument",
		})}, []string{testVariableName}},
		{"malformed detail", UIEvents{missing(testVariableName), diagnosticEvent(t, Diagnostic{
			Severity: DiagnosticSeverityError, Summary: DiagnosticMissingVariable, Detail: "unrecognised format",
		})}, nil},
		{"empty variable name", UIEvents{missing("")}, nil},
		{"unterminated name", UIEvents{diagnosticEvent(t, Diagnostic{
			Severity: DiagnosticSeverityError,
			Summary:  DiagnosticMissingVariable, Detail: `The root module input variable "`,
		})}, nil},
		{"no errors", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.Equal(t, tt.want, tt.events.MissingVariables()) })
	}
}
