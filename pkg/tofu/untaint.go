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
	"errors"
	"fmt"
	"io"
	"time"
)

type UntaintInput struct {
	Address string `json:"address"`
}

func (t *Tofu) Untaint(
	ctx context.Context,
	workspaceName, workingDir string,
	input *UntaintInput,
	lockTimeout time.Duration,
	stdout, stderr io.Writer,
) (UIEvents, error) {
	output, runErr := t.tofuCmd(
		ctx,
		workspaceName,
		stdout,
		stderr,
		FlagChdir, workingDir,
		OperationUntaint,
		FlagJSON,
		fmt.Sprintf("-lock-timeout=%s", lockTimeout),
		input.Address,
	)
	if runErr != nil {
		runErr = fmt.Errorf("error untainting resource: %w", runErr)
	}
	if output == nil {
		return nil, runErr
	}

	events, decodeErr := decodeUIEvents(bytes.NewReader(output.Stdout.Bytes()))
	if runErr != nil {
		runErr = classifyDiagnosticFailure(
			events,
			runErr,
			ErrInvalidUntaintCommand,
			"Invalid address",
			"Invalid target address",
			"No such resource instance",
			"Resource instance is not tainted",
		)
	}

	return events, errors.Join(runErr, decodeErr)
}
