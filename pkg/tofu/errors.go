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
	"slices"
	"strings"
)

var (
	ErrInvalidUntaintCommand  = errors.New("invalid untaint command")
	ErrInvalidProviderAddress = errors.New("invalid provider address")
	ErrInvalidConfiguration   = errors.New("invalid configuration")
	ErrInvalidImportCommand   = errors.New("invalid import command")
	ErrInvalidLockID          = errors.New("state lock ID does not match the current lock")
	ErrInvalidStateAddress    = errors.New("invalid state address")
	ErrInvalidStatePush       = errors.New("invalid state push")
	ErrPlanVersionMismatch    = errors.New("saved plan was created by a different engine version")
	ErrStalePlan              = errors.New("saved plan is stale or belongs to a different state")
)

type Diagnostic struct {
	Severity string `json:"severity"`
	Summary  string `json:"summary"`
	Detail   string `json:"detail,omitempty"`
}

func (events UIEvents) ErrorDiagnostics() []Diagnostic {
	var diagnostics []Diagnostic

	for _, event := range events {
		if event.Type != MessageDiagnostic {
			continue
		}

		var diagnostic Diagnostic
		if err := json.Unmarshal(event.Diagnostic, &diagnostic); err != nil {
			continue
		}
		if diagnostic.Severity != DiagnosticSeverityError {
			continue
		}

		diagnostics = append(diagnostics, diagnostic)
	}

	return diagnostics
}

func IsNotRetryable(cause error) bool {
	return errors.Is(cause, ErrInvalidUntaintCommand) ||
		errors.Is(cause, ErrStalePlan) ||
		errors.Is(cause, ErrInvalidImportCommand) ||
		errors.Is(cause, ErrInvalidStateAddress) ||
		errors.Is(cause, ErrInvalidStatePush) ||
		errors.Is(cause, ErrInvalidProviderAddress) ||
		errors.Is(cause, ErrPlanVersionMismatch) ||
		errors.Is(cause, ErrInvalidConfiguration)
}

func classifyDiagnosticFailure(
	events UIEvents,
	cause, classification error,
	summaries ...string,
) error {
	if cause == nil {
		return nil
	}

	for _, diagnostic := range events.ErrorDiagnostics() {
		if slices.Contains(summaries, diagnostic.Summary) {
			return fmt.Errorf("%w: %w", classification, cause)
		}
	}

	return cause
}

func classifyConfigurationFailure(events UIEvents, cause error) error {
	return classifyDiagnosticFailure(
		events,
		cause,
		ErrInvalidConfiguration,
		"Reference to undeclared resource",
		"Invalid resource type",
		"Variables not allowed",
		DiagnosticMissingVariable,
	)
}

func (events UIEvents) MissingVariables() []string {
	var names []string

	for _, diagnostic := range events.ErrorDiagnostics() {
		// Don't prompt when there are unrelated configuration errors.
		if diagnostic.Summary != DiagnosticMissingVariable {
			return nil
		}

		remainder, ok := strings.CutPrefix(
			diagnostic.Detail,
			`The root module input variable "`,
		)
		if !ok {
			return nil
		}

		name, _, found := strings.Cut(remainder, `"`)
		if !found || name == "" {
			return nil
		}

		names = append(names, name)
	}

	slices.Sort(names)
	return slices.Compact(names)
}
