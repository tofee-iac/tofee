/*
 * Copyright 2026 Toforal authors <https://github.com/toforal/toforal/graphs/contributors>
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
	"fmt"
	"io"
	"os/exec"
)

type Output struct {
	Stdout bytes.Buffer
	Stderr bytes.Buffer
}

func Apply(ctx context.Context, workingDir string, stdout, stderr io.Writer) error {
	_, err := tofuCmd(ctx, stdout, stderr, "-chdir", workingDir, "apply", "-auto-approve")
	if err != nil {
		return fmt.Errorf("error initialising tofu: %w", err)
	}

	return nil
}

func Init(ctx context.Context, workingDir string, stdout, stderr io.Writer) error {
	_, err := tofuCmd(ctx, stdout, stderr, "-chdir", workingDir, "init")
	if err != nil {
		return fmt.Errorf("error initialising tofu: %w", err)
	}

	return nil
}

func Version(ctx context.Context) (string, error) {
	output, err := tofuCmd(ctx, nil, nil, "version", "-json")
	if err != nil {
		return "", fmt.Errorf("error getting tofu version: %w", err)
	}

	var result struct {
		Version string `json:"terraform_version"`
	}

	if err := json.Unmarshal(output.Stdout.Bytes(), &result); err != nil {
		return "", fmt.Errorf("error decoding tofu version: %w", err)
	}

	if result.Version == "" {
		return "", fmt.Errorf("tofu returned an empty version")
	}

	return result.Version, nil
}

func captureAndStream(buffer, stream io.Writer) io.Writer {
	if stream == nil {
		return buffer
	}

	return io.MultiWriter(buffer, stream)
}

func tofuCmd(ctx context.Context, stdout, stderr io.Writer, args ...string) (*Output, error) {
	path, err := exec.LookPath("tofu")
	if err != nil {
		return nil, fmt.Errorf("OpenTofu executable not found: %w", err)
	}

	output := &Output{
		Stdout: bytes.Buffer{},
		Stderr: bytes.Buffer{},
	}

	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdout = captureAndStream(&output.Stdout, stdout)
	cmd.Stderr = captureAndStream(&output.Stderr, stderr)

	err = cmd.Run()
	if err != nil {
		err = fmt.Errorf("error running tofu command: %w", err)
	}

	return output, err
}
