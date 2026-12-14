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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

type ImportInput struct {
	Address string `json:"address"`
	ID      string `json:"id"`
}

func (t *Tofu) Import(
	ctx context.Context,
	workspaceName, workingDir string,
	input *ImportInput,
	lockTimeout time.Duration,
	stdout, stderr io.Writer,
) (UIEvents, error) {
	output, runErr := t.tofuCmd(
		ctx,
		workspaceName,
		stdout,
		stderr,
		"-chdir", workingDir,
		OperationImport,
		"-json",
		fmt.Sprintf("-lock-timeout=%s", lockTimeout),
		input.Address,
		input.ID,
	)
	if runErr != nil {
		runErr = fmt.Errorf("error importing resource: %w", runErr)
	}
	if output == nil {
		return nil, runErr
	}

	events, decodeErr := decodeUIEvents(bytes.NewReader(output.Stdout.Bytes()))
	if runErr != nil {
		runErr = classifyImportFailure(events, runErr)
	}

	return events, errors.Join(runErr, decodeErr)
}

func classifyImportFailure(events UIEvents, cause error) error {
	for _, event := range events {
		if event.Type != MessageDiagnostic {
			continue
		}

		var diagnostic struct {
			Severity string `json:"severity"`
			Summary  string `json:"summary"`
		}
		if err := json.Unmarshal(event.Diagnostic, &diagnostic); err != nil {
			continue
		}
		if diagnostic.Severity != DiagnosticSeverityError {
			continue
		}

		switch diagnostic.Summary {
		case "Invalid address",
			"Invalid target resource address",
			"No OpenTofu configuration files",
			"No Terraform configuration files",
			"Import to non-existent module",
			"Resource already managed by OpenTofu",
			"Resource already managed by Terraform":
			return fmt.Errorf("%w: %w", ErrInvalidImportCommand, cause)
		}
	}

	return cause
}
