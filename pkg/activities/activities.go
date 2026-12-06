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

package activities

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/utils"
	"go.temporal.io/sdk/activity"
)

type Activities struct {
	tf     *tofu.Tofu
	tmpDir string
}

type commandOutput struct {
	Stdout io.Writer
	Stderr io.Writer

	stdoutText bytes.Buffer
	stderrText bytes.Buffer
	stdoutLog  *utils.LineWriter
	stderrLog  *utils.LineWriter
}

func NewActivities(backendAddress, tmpDir string) (*Activities, error) {
	tf, err := tofu.New(backendAddress)
	if err != nil {
		return nil, fmt.Errorf("error create tofu instance: %w", err)
	}

	return &Activities{
		tf:     tf,
		tmpDir: tmpDir,
	}, nil
}

func newCommandOutput(ctx context.Context) *commandOutput {
	logger := activity.GetLogger(ctx)

	output := &commandOutput{
		stdoutLog: &utils.LineWriter{
			LogLine: func(line string) {
				logger.Info("OpenTofu output", "stream", "stdout", "line", line)
			},
		},
		stderrLog: &utils.LineWriter{
			LogLine: func(line string) {
				logger.Warn("OpenTofu output", "stream", "stderr", "line", line)
			},
		},
	}

	output.Stdout = io.MultiWriter(&output.stdoutText, output.stdoutLog)
	output.Stderr = io.MultiWriter(&output.stderrText, output.stderrLog)

	return output
}

func (o *commandOutput) Flush() {
	o.stdoutLog.Flush()
	o.stderrLog.Flush()
}
