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
	"errors"
	"fmt"
	"testing"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/temporal"
)

const testOperationFailedMessage = "The operation failed. See log for details."

func failureDiagnostic(t *testing.T, summary, detail string) tofu.UIEvent {
	t.Helper()
	data, err := json.Marshal(tofu.Diagnostic{Severity: tofu.DiagnosticSeverityError, Summary: summary, Detail: detail})
	require.NoError(t, err)
	return tofu.UIEvent{Type: tofu.MessageDiagnostic, Diagnostic: data}
}

func TestOperationFailureRoundTrip(t *testing.T) {
	t.Parallel()
	for _, errorType := range []string{
		TypeInitFailed, TypePlanFailed, TypeApplyFailed, TypePlanVersionMismatch, TypeImportFailed,
		TypeStateRemoveFailed, TypeStateMoveFailed, TypeStatePushFailed, TypeStateReplaceProviderFailed, TypeUntaintFailed,
	} {
		t.Run(errorType, func(t *testing.T) {
			t.Parallel()
			events := tofu.UIEvents{
				{Type: tofu.MessageApplyComplete, Message: "Resource created"},
				failureDiagnostic(t, "Invalid address", "Use an instance address."),
			}
			cause := fmt.Errorf("command: %w", tofu.ErrInvalidStateAddress)
			original := NewOperationFailureError("test", errorType, events, "raw output", cause)
			assert.ErrorIs(t, original, cause)
			assert.ErrorIs(t, original, tofu.ErrInvalidStateAddress)
			fc := temporal.GetDefaultFailureConverter()
			decoded := fc.FailureToError(fc.ErrorToFailure(original))
			var appErr *temporal.ApplicationError
			require.ErrorAs(t, decoded, &appErr)
			assert.Equal(t, errorType, appErr.Type())
			assert.True(t, appErr.NonRetryable())
			wrapped := fmt.Errorf("waiting for update: %w", temporal.NewApplicationErrorWithCause("child failed", "WorkflowFailure", decoded))
			got, err := OperationFailureEvents(wrapped)
			require.NoError(t, err)
			assert.Equal(t, events, got)
			assert.Equal(t, &tofu.UIError{Code: errorType, Message: "OpenTofu test failed:\nInvalid address\n\nUse an instance address."},
				OperationUIError(wrapped))
		})
	}
}

func TestNewOperationFailureErrorMessage(t *testing.T) {
	t.Parallel()
	diagnostic := failureDiagnostic(t, "  Invalid configuration  ", "  Check the resource.  ")
	fallback := failureDiagnostic(t, "", "")
	fallback.Message = "  Error reported by provider  "
	warning := tofu.UIEvent{Type: tofu.MessageDiagnostic, Diagnostic: json.RawMessage(`{"severity":"warning","summary":"Ignore me"}`)}
	unrelated := diagnostic
	unrelated.Type = tofu.MessageOutputs
	for _, tt := range []struct {
		name         string
		events       tofu.UIEvents
		output, want string
	}{
		{"diagnostics first", tofu.UIEvents{diagnostic}, "raw output", "Invalid configuration\n\nCheck the resource."},
		{
			"multiple diagnostics",
			tofu.UIEvents{diagnostic, failureDiagnostic(t, "Second error", "")},
			"",
			"Invalid configuration\n\nCheck the resource.\n\nSecond error",
		},
		{"event fallback", tofu.UIEvents{fallback}, "raw output", "Error reported by provider"},
		{
			"output fallback",
			tofu.UIEvents{warning, unrelated, {Type: tofu.MessageDiagnostic, Diagnostic: json.RawMessage(`{`)}},
			"  command stderr\n", "command stderr",
		},
		{"cause fallback", nil, " \n ", "connection reset"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cause := errors.New("connection reset")
			err := NewOperationFailureError(tofu.OperationPlan, TypePlanFailed, tt.events, tt.output, cause)
			var appErr *temporal.ApplicationError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "OpenTofu plan failed:\n"+tt.want, appErr.Message())
			assert.False(t, appErr.NonRetryable())
			assert.ErrorIs(t, err, cause)
		})
	}
}

func TestOperationFailureEventsUnavailable(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		err       error
		wantError bool
	}{
		{"nil", nil, false},
		{"ordinary", errors.New("connection reset"), false},
		{"unknown type", temporal.NewApplicationError("unknown", "UnknownFailure"), false},
		{"missing details", temporal.NewApplicationError("failed", TypeApplyFailed), false},
		{"malformed details", temporal.NewApplicationError("failed", TypeApplyFailed, "not failure details"), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			errToDecode := tt.err
			if errToDecode != nil {
				fc := temporal.GetDefaultFailureConverter()
				errToDecode = fc.FailureToError(fc.ErrorToFailure(errToDecode))
			}
			got, err := OperationFailureEvents(errToDecode)
			assert.Equal(t, tt.wantError, err != nil)
			assert.Nil(t, got)
		})
	}
}

func TestOperationUIError(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name          string
		err           error
		code, message string
	}{
		{
			"unavailable plan", temporal.NewApplicationError("internal details", TypePlanUnavailable),
			TypePlanUnavailable, "This plan is no longer available. Generate a new plan.",
		},
		{
			"missing plan", temporal.NewApplicationError("internal details", TypePlanNotFound), TypePlanNotFound,
			"The requested plan could not be found.",
		},
		{
			"pending plan", temporal.NewApplicationError("internal details", TypePlanNotReady), TypePlanNotReady,
			"The requested plan is not ready.",
		},
		{"lock ownership", temporal.NewApplicationError("Recovery stopped", TypeInvalidLockID), TypeInvalidLockID, "Recovery stopped"},
		{
			"CLI message",
			gh.FatalError{Msg: "Unable to connect", Cause: errors.New("private details")},
			TypeOperationFailed,
			"Unable to connect",
		},
		{"empty CLI message", gh.FatalError{Cause: errors.New("private details")}, TypeOperationFailed, testOperationFailedMessage},
		{
			"unknown application error", temporal.NewApplicationError("private details", "UnknownFailure"), TypeOperationFailed,
			testOperationFailedMessage,
		},
		{"ordinary error", errors.New("private details"), TypeOperationFailed, testOperationFailedMessage},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := OperationUIError(fmt.Errorf("outer wrapper: %w", tt.err))
			assert.Equal(t, &tofu.UIError{Code: tt.code, Message: tt.message}, got)
		})
	}
}

func TestVersionMismatchFailureRoundTrip(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name             string
		cause            error
		wantType         string
		wantNonRetryable bool
	}{
		{
			name: "version mismatch", cause: fmt.Errorf("command: %w", tofu.ErrPlanVersionMismatch),
			wantType: TypePlanVersionMismatch, wantNonRetryable: true,
		},
		{name: "ordinary apply failure", cause: errors.New("provider unavailable"), wantType: TypeApplyFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			events := tofu.UIEvents{failureDiagnostic(t, "Plan could not be read", "Original diagnostic detail")}
			original := NewOperationFailureError(tofu.OperationApply, TypeApplyFailed, events, "stderr", tt.cause)
			assert.ErrorIs(t, original, tt.cause)
			converter := temporal.GetDefaultFailureConverter()
			decoded := converter.FailureToError(converter.ErrorToFailure(original))
			wrapped := fmt.Errorf("update: %w", decoded)
			var appErr *temporal.ApplicationError
			require.ErrorAs(t, wrapped, &appErr)
			assert.Equal(t, tt.wantType, appErr.Type())
			assert.Equal(t, tt.wantNonRetryable, appErr.NonRetryable())
			got, err := OperationFailureEvents(wrapped)
			require.NoError(t, err)
			assert.Equal(t, events, got)
			assert.Equal(t, &tofu.UIError{Code: tt.wantType, Message: appErr.Message()}, OperationUIError(wrapped))
		})
	}
}
