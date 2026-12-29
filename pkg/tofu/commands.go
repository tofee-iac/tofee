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
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Tofu struct {
	backendAddress      string
	providerCache       string
	variableEnvironment map[string]string
}

type Output struct {
	Stdout bytes.Buffer
	Stderr bytes.Buffer
}

func (t *Tofu) Apply(
	ctx context.Context,
	workspaceName, workingDir, planFile string,
	destroy bool,
	variables VariableInputs,
	lockTimeout time.Duration,
	stdout, stderr io.Writer,
) (UIEvents, error) {
	if destroy && planFile != "" {
		return nil, fmt.Errorf("destroy mode cannot be combined with a saved plan")
	}

	args := []string{
		FlagChdir,
		workingDir,
		OperationApply,
		FlagJSON,
		fmt.Sprintf("-lock-timeout=%s", lockTimeout),
	}

	variableArgs, err := variables.Args(workingDir)
	if err != nil {
		return nil, fmt.Errorf("prepare apply variables: %w", err)
	}
	args = append(args, variableArgs...)

	if planFile == "" {
		args = append(args, FlagAutoApprove)
		if destroy {
			args = append(args, "-destroy")
		}
	} else {
		args = append(args, planFile)
	}

	output, runErr := t.tofuCmd(ctx, workspaceName, stdout, stderr, args...)
	if runErr != nil {
		runErr = fmt.Errorf("error applying tofu: %w", runErr)
	}

	if output == nil {
		return nil, runErr
	}

	events, decodeErr := decodeUIEvents(bytes.NewReader(output.Stdout.Bytes()))

	if runErr != nil && planFile != "" {
		runErr = classifyApplyFailure(events, runErr)
	}

	return events, errors.Join(runErr, decodeErr)
}

func (t *Tofu) Init(
	ctx context.Context,
	workspaceName,
	workingDir string,
	variables VariableInputs,
	stdout, stderr io.Writer,
) (UIEvents, error) {
	variableArgs, err := variables.Args(workingDir)
	if err != nil {
		return nil, err
	}

	args := []string{
		FlagChdir, workingDir,
		OperationInit,
		FlagJSON,
	}
	args = append(args, variableArgs...)

	output, runErr := t.tofuCmd(ctx, workspaceName, stdout, stderr, args...)
	if runErr != nil {
		runErr = fmt.Errorf("error initialising tofu: %w", runErr)
	}
	if output == nil {
		return nil, runErr
	}

	events, decodeErr := decodeUIEvents(bytes.NewReader(output.Stdout.Bytes()))
	runErr = classifyConfigurationFailure(events, runErr)
	events, promptErr := t.withVariablePrompts(ctx, workspaceName, workingDir, events)

	return events, errors.Join(runErr, decodeErr, promptErr)
}

func (t *Tofu) Plan(
	ctx context.Context,
	workspaceName, workingDir, outDir string,
	destroy, refreshOnly bool,
	replace []string,
	variables VariableInputs,
	lockTimeout time.Duration,
	stdout, stderr io.Writer,
) (*PlanResult, error) {
	planFile := filepath.Join(outDir, PlanFile)

	args := []string{
		FlagChdir, workingDir,
		OperationPlan,
		FlagJSON,
		"-detailed-exitcode",
		"-out", planFile,
		fmt.Sprintf("-lock-timeout=%s", lockTimeout),
	}

	if destroy {
		args = append(args, "-destroy")
	}

	if refreshOnly {
		args = append(args, "-refresh-only")
	}

	for _, address := range replace {
		args = append(args, fmt.Sprintf("-replace=%s", address))
	}

	variableArgs, err := variables.Args(workingDir)
	if err != nil {
		return nil, fmt.Errorf("prepare plan variables: %w", err)
	}
	args = append(args, variableArgs...)

	output, runErr := t.tofuCmd(
		ctx,
		workspaceName,
		stdout,
		stderr,
		args...,
	)
	hasChanges := false
	if exitErr, ok := errors.AsType[*exec.ExitError](runErr); ok &&
		exitErr.ExitCode() == ExitCodeChanges {
		hasChanges = true
		runErr = nil
	}

	if runErr != nil {
		runErr = fmt.Errorf("error planning tofu: %w", runErr)
	}

	// Executable lookup can fail before an Output is created.
	if output == nil {
		return nil, runErr
	}

	events, decodeErr := decodeUIEvents(bytes.NewReader(output.Stdout.Bytes()))
	runErr = classifyConfigurationFailure(events, runErr)
	events, promptErr := t.withVariablePrompts(ctx, workspaceName, workingDir, events)

	result := &PlanResult{
		Events:     events,
		HasChanges: hasChanges,
	}

	// Preserve any decoded diagnostics even when planning fails.
	if err := errors.Join(runErr, decodeErr, promptErr); err != nil {
		return result, err
	}

	plan, err := os.ReadFile(planFile)
	if err != nil {
		return nil, fmt.Errorf("read plan file: %w", err)
	}

	result.Plan = plan

	details, err := t.showPlan(ctx, workspaceName, workingDir, planFile, variableArgs, stderr)
	if err != nil {
		return result, err
	}
	result.Details = details
	return result, nil
}

func (t *Tofu) Unlock(
	ctx context.Context,
	workspaceName, workingDir, lockID string,
	stdout, stderr io.Writer,
) error {
	if lockID == "" {
		return fmt.Errorf("%w: lock ID is required", ErrInvalidLockID)
	}

	output, runErr := t.tofuCmd(
		ctx,
		workspaceName,
		stdout,
		stderr,
		FlagChdir, workingDir,
		"force-unlock",
		FlagJSON,
		"-force", lockID,
	)
	if err := ctx.Err(); err != nil {
		return err
	}

	if runErr == nil {
		return nil
	}

	if output != nil {
		events, decodeErr := decodeUIEvents(
			bytes.NewReader(output.Stdout.Bytes()),
		)
		if decodeErr == nil {
			return classifyUnlockFailure(events, runErr)
		}
	}

	return fmt.Errorf("unlock state: %w", runErr)
}

func (t *Tofu) Version(ctx context.Context) (string, error) {
	output, err := t.tofuCmd(ctx, "", nil, nil, "version", FlagJSON)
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

func (t *Tofu) captureAndStream(buffer, stream io.Writer) io.Writer {
	if stream == nil {
		return buffer
	}

	return io.MultiWriter(buffer, stream)
}

func (t *Tofu) tofuCmd(ctx context.Context, workspaceName string, stdout, stderr io.Writer, args ...string) (*Output, error) {
	path, err := exec.LookPath("tofu")
	if err != nil {
		return nil, fmt.Errorf("OpenTofu executable not found: %w", err)
	}

	output := &Output{
		Stdout: bytes.Buffer{},
		Stderr: bytes.Buffer{},
	}

	cmd := exec.CommandContext(ctx, path, args...)

	backendURL := fmt.Sprintf("%s/state/%s", t.backendAddress, workspaceName)

	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")

		return strings.EqualFold(name, "TF_DATA_DIR") ||
			(t.variableEnvironment != nil &&
				strings.HasPrefix(name, VariableEnvironmentPrefix))
	})

	cmd.Env = append(
		cmd.Env,
		fmt.Sprintf("TF_DATA_DIR=%s", DataDirectory),
		"TF_HTTP_UPDATE_METHOD=POST",
		fmt.Sprintf("TF_HTTP_ADDRESS=%s", backendURL),
		"TF_HTTP_LOCK_METHOD=LOCK",
		fmt.Sprintf("TF_HTTP_LOCK_ADDRESS=%s", backendURL),
		"TF_HTTP_UNLOCK_METHOD=UNLOCK",
		fmt.Sprintf("TF_HTTP_UNLOCK_ADDRESS=%s", backendURL),
	)

	for name, value := range t.variableEnvironment {
		cmd.Env = append(
			cmd.Env,
			fmt.Sprintf("%s%s=%s", VariableEnvironmentPrefix, name, value),
		)
	}

	if workspaceName != "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("TF_VAR_workspace=%s", workspaceName))
	}

	if t.providerCache != "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("TF_PLUGIN_CACHE_DIR=%s", t.providerCache))
	}

	cmd.Stdout = t.captureAndStream(&output.Stdout, stdout)
	cmd.Stderr = t.captureAndStream(&output.Stderr, stderr)

	err = cmd.Run()
	if err != nil {
		err = fmt.Errorf("error running tofu command: %w", err)
	}

	return output, err
}

func New(backendAddress, providerCache string) (*Tofu, error) {
	if backendAddress == "" {
		return nil, fmt.Errorf("backendAddress is a required field")
	}

	return &Tofu{
		backendAddress: backendAddress,
		providerCache:  providerCache,
	}, nil
}

func HasManagedResources(data []byte) (bool, error) {
	var state TFState

	if len(data) > 0 {
		if err := json.Unmarshal(data, &state); err != nil {
			return false, fmt.Errorf("decode state: %w", err)
		}

		if state.Version != StateFormatVersion {
			return false, fmt.Errorf("unsupported state version: %d", state.Version)
		}

		for _, resource := range state.Resources {
			if resource.Mode == ResourceModeManaged && len(resource.Instances) > 0 {
				return true, nil
			}
		}
	}

	return false, nil
}

func Version(ctx context.Context) (string, error) {
	t := &Tofu{}

	return t.Version(ctx)
}

func classifyApplyFailure(events UIEvents, cause error) error {
	if cause == nil {
		return nil
	}

	for _, diagnostic := range events.ErrorDiagnostics() {
		if diagnostic.Summary == "Failed to read plan from plan file" &&
			strings.Contains(diagnostic.Detail, "plan file was created by ") &&
			strings.Contains(diagnostic.Detail, "plan files cannot be transferred between different") {
			return fmt.Errorf("%w: %w", ErrPlanVersionMismatch, cause)
		}
	}

	return classifyDiagnosticFailure(
		events,
		cause,
		ErrStalePlan,
		"Saved plan is stale",
		"Saved plan does not match the given state",
	)
}

func classifyUnlockFailure(events UIEvents, cause error) error {
	const invalidLockDiagnostic = "Failed to unlock state: Unexpected HTTP response code 409"

	var messages []string

	for _, diagnostic := range events.ErrorDiagnostics() {
		summary := strings.TrimSpace(diagnostic.Summary)

		// Specific to our HTTP backend: UNLOCK returns 409 for an ID mismatch.
		if summary == invalidLockDiagnostic {
			return fmt.Errorf("%w: %w", ErrInvalidLockID, cause)
		}

		message := summary
		if detail := strings.TrimSpace(diagnostic.Detail); detail != "" {
			if message != "" {
				message += "\n"
			}
			message += detail
		}

		if message != "" {
			messages = append(messages, message)
		}
	}

	if len(messages) > 0 {
		return fmt.Errorf(
			"unlock state: %s: %w",
			strings.Join(messages, "\n"),
			cause,
		)
	}

	return fmt.Errorf("unlock state: %w", cause)
}
