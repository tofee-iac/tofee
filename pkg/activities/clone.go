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
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.temporal.io/sdk/activity"
)

//go:embed tofee_override.tf
var backendOverride []byte

type CloneInput struct {
	DependencyLock []byte `json:"dependencyLock,omitempty"`
	FilePath       string `json:"filePath"`
}

type CloneResult struct {
	Dir string `json:"directory"`
}

func (a *Activities) Clone(ctx context.Context, input *CloneInput) (*CloneResult, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Cloning workspace", "filePath", input.FilePath)

	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	logger.Debug("Creating parent directory", "path", a.tmpDir)
	parent := filepath.Join(a.tmpDir, "tofee")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		logger.Error("Error creating parent directory", "error", err)
		return nil, err
	}

	logger.Debug("Creating temporary directory")
	target, err := os.MkdirTemp(parent, "clone-*")
	if err != nil {
		logger.Error("Error creating temporary directory", "error", err)
		return nil, err
	}

	result := &CloneResult{Dir: target}

	logger.Debug("Copying files to temp directory", "target", result.Dir, "source", input.FilePath)
	if err := os.CopyFS(target, os.DirFS(input.FilePath)); err != nil {
		logger.Error("Error copying files", "target", target, "source", input.FilePath)
		return nil, err
	}

	if len(input.DependencyLock) > 0 {
		lockPath := filepath.Join(target, ".terraform.lock.hcl")

		if err := os.WriteFile(lockPath, input.DependencyLock, 0o600); err != nil {
			return nil, fmt.Errorf("error restoring dependency lock file: %w", err)
		}
	}

	logger.Debug("Removing .terraform directory")
	tfDir := filepath.Join(target, ".terraform")
	if err := os.RemoveAll(tfDir); err != nil {
		return nil, fmt.Errorf("error remving .terraform directory: %w", err)
	}

	logger.Debug("Removing any terraform state files")
	tfStateFiles := filepath.Join(target, "terraform.tfstate*")
	if err := a.deleteMatchingFiles(tfStateFiles); err != nil {
		return nil, fmt.Errorf("error deleting .terraform state files: %w", err)
	}

	logger.Debug("Copying the state override path")
	overridePath, err := a.backendOverridePath(target)
	if err != nil {
		logger.Error("Error choosing backend override filename", "error", err)
		return nil, err
	}

	if err := os.WriteFile(overridePath, backendOverride, 0o600); err != nil {
		logger.Error("Error writing backend override", "path", overridePath, "error", err)
		return nil, err
	}

	return result, nil
}

func (a *Activities) deleteMatchingFiles(pattern string) error {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}

	for _, path := range matches {
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	return nil
}

func (a *Activities) backendOverridePath(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read workspace directory: %w", err)
	}

	// ReadDir returns entries sorted by filename.
	var last string
	for _, entry := range entries {
		if !entry.IsDir() {
			last = entry.Name()
		}
	}

	name := "tofee_override.tf"

	for attempts := 0; attempts <= len(last); attempts++ {
		if name > last {
			return filepath.Join(dir, name), nil
		}

		if attempts == 0 {
			name = "_" + name
		}
		name = "z" + name
	}

	return "", fmt.Errorf(
		"cannot sort backend override after %q using a z prefix",
		last,
	)
}
