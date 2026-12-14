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
	"os"
	"path/filepath"
	"time"
)

type StatePushInput struct {
	State []byte `json:"state"`
	Force bool   `json:"force,omitempty"`
}

func (t *Tofu) StatePush(
	ctx context.Context,
	workspaceName, workingDir string,
	input *StatePushInput,
	lockTimeout time.Duration,
	stdout, stderr io.Writer,
) (UIEvents, error) {
	stateFile := filepath.Join(workingDir, PushedStateFile)
	if err := os.WriteFile(stateFile, input.State, 0o600); err != nil {
		return nil, fmt.Errorf("write state for push: %w", err)
	}

	args := []string{
		FlagChdir, workingDir,
		CommandState, CommandStatePush,
		FlagJSON,
		fmt.Sprintf("-lock-timeout=%s", lockTimeout),
	}
	if input.Force {
		args = append(args, "-force")
	}
	args = append(args, stateFile)

	output, runErr := t.tofuCmd(ctx, workspaceName, stdout, stderr, args...)
	if runErr != nil {
		runErr = fmt.Errorf("error pushing state: %w", runErr)
	}
	if output == nil {
		return nil, runErr
	}

	events, decodeErr := decodeUIEvents(bytes.NewReader(output.Stdout.Bytes()))
	if runErr != nil {
		runErr = classifyDiagnosticFailure(
			events,
			runErr,
			ErrInvalidStatePush,
			"Failed to write the imported state",
			fmt.Sprintf("Failed to read source state %q", stateFile),
		)
	}

	return events, errors.Join(runErr, decodeErr)
}
