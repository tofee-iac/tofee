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

package tofeeerrors

import (
	"errors"
	"fmt"

	"github.com/tofee-iac/tofee/pkg/tofu"
	temporalSDK "go.temporal.io/sdk/temporal"
)

type ApplyFailureDetails struct {
	Events tofu.UIEvents `json:"events"`
}

func ApplyFailureEvents(err error) (tofu.UIEvents, error) {
	for current := err; current != nil; current = errors.Unwrap(current) {
		appErr, ok := current.(*temporalSDK.ApplicationError)
		if !ok || appErr.Type() != TypeApplyFailed {
			continue
		}

		if !appErr.HasDetails() {
			return nil, nil
		}

		var details ApplyFailureDetails
		if err := appErr.Details(&details); err != nil {
			return nil, fmt.Errorf("decode failed apply events: %w", err)
		}

		return details.Events, nil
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
		case TypeApplyFailed:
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
		}
	}

	return &tofu.UIError{
		Code:    TypeOperationFailed,
		Message: "The operation failed. Use --log-level debug for details.",
	}
}
