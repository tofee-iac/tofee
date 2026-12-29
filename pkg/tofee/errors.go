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
	"strings"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/tofee-iac/tofee/pkg/tofu"
	temporalSDK "go.temporal.io/sdk/temporal"
)

type OperationFailureDetails struct {
	Events tofu.UIEvents `json:"events"`
}

func OperationFailureEvents(err error) (tofu.UIEvents, error) {
	for current := err; current != nil; current = errors.Unwrap(current) {
		appErr, ok := current.(*temporalSDK.ApplicationError)
		if !ok {
			continue
		}

		switch appErr.Type() {
		case TypeInitFailed, TypePlanFailed, TypeApplyFailed, TypePlanVersionMismatch,
			TypeImportFailed, TypeStateRemoveFailed, TypeStateMoveFailed,
			TypeStatePushFailed, TypeStateReplaceProviderFailed, TypeUntaintFailed:
			if !appErr.HasDetails() {
				return nil, nil
			}

			var details OperationFailureDetails
			if err := appErr.Details(&details); err != nil {
				return nil, fmt.Errorf("decode operation failure events: %w", err)
			}

			return details.Events, nil
		}
	}

	return nil, nil
}

func OperationUIError(err error) *tofu.UIError {
	for current := err; current != nil; current = errors.Unwrap(current) {
		appErr, ok := current.(*temporalSDK.ApplicationError)
		if !ok {
			continue
		}

		switch appErr.Type() {
		case TypeInitFailed, TypePlanFailed, TypeApplyFailed, TypePlanVersionMismatch,
			TypeImportFailed, TypeStateRemoveFailed, TypeStateMoveFailed,
			TypeStatePushFailed, TypeStateReplaceProviderFailed, TypeUntaintFailed:
			return &tofu.UIError{
				Code:    appErr.Type(),
				Message: appErr.Message(),
			}
		case TypePlanUnavailable:
			return &tofu.UIError{
				Code:    appErr.Type(),
				Message: "This plan is no longer available. Generate a new plan.",
			}
		case TypePlanNotFound:
			return &tofu.UIError{
				Code:    appErr.Type(),
				Message: "The requested plan could not be found.",
			}
		case TypePlanNotReady:
			return &tofu.UIError{
				Code:    appErr.Type(),
				Message: "The requested plan is not ready.",
			}
		case TypeInvalidLockID:
			return &tofu.UIError{
				Code:    appErr.Type(),
				Message: appErr.Message(),
			}
		}
	}

	if fatalErr, ok := errors.AsType[gh.FatalError](err); ok && fatalErr.Msg != "" {
		return &tofu.UIError{
			Code:    TypeOperationFailed,
			Message: fatalErr.Msg,
		}
	}

	return &tofu.UIError{
		Code:    TypeOperationFailed,
		Message: "The operation failed. See log for details.",
	}
}

func NewOperationFailureError(
	operation, errorType string,
	events tofu.UIEvents,
	output string,
	cause error,
) error {
	message := diagnosticMessage(events)
	if message == "" {
		message = strings.TrimSpace(output)
	}
	if message == "" {
		message = cause.Error()
	}
	if errors.Is(cause, tofu.ErrPlanVersionMismatch) {
		errorType = TypePlanVersionMismatch
	}

	return temporalSDK.NewApplicationErrorWithOptions(
		fmt.Sprintf("OpenTofu %s failed:\n%s", operation, message),
		errorType,
		temporalSDK.ApplicationErrorOptions{
			NonRetryable: tofu.IsNotRetryable(cause),
			Cause:        cause,
			Details: []any{
				OperationFailureDetails{Events: events},
			},
		},
	)
}

func diagnosticMessage(events tofu.UIEvents) string {
	var messages []string

	for _, event := range events {
		if event.Type != tofu.MessageDiagnostic {
			continue
		}

		var diagnostic tofu.Diagnostic
		if err := json.Unmarshal(event.Diagnostic, &diagnostic); err != nil {
			continue
		}
		if diagnostic.Severity != tofu.DiagnosticSeverityError {
			continue
		}

		message := strings.TrimSpace(diagnostic.Summary)
		if detail := strings.TrimSpace(diagnostic.Detail); detail != "" {
			if message != "" {
				message += "\n\n"
			}
			message += detail
		}
		if message == "" {
			message = strings.TrimSpace(event.Message)
		}
		if message != "" {
			messages = append(messages, message)
		}
	}

	return strings.Join(messages, "\n\n")
}
