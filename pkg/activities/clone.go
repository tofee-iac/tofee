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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"

	"go.temporal.io/sdk/activity"
)

type CloneInput struct {
	DependencyLock []byte `json:"dependencyLock,omitempty"`
	FilePath       string `json:"filePath"`
	Snapshot       []byte `json:"snapshot,omitempty"`
}

type CloneResult struct {
	Dir string `json:"directory"`
}

func (a *Activities) Clone(ctx context.Context, input *CloneInput) (*CloneResult, error) {
	logger := activity.GetLogger(ctx)
	logger.Debug("Preparing execution directory", "filePath", input.FilePath, "fromSnapshot", len(input.Snapshot) > 0)

	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	logger.Debug("Creating temporary directory")
	target, err := os.MkdirTemp(a.tmpDir, "clone-*")
	if err != nil {
		logger.Error("Error creating temporary directory", "error", err)
		return nil, err
	}

	result := &CloneResult{Dir: target}

	if len(input.Snapshot) > 0 {
		logger.Debug("Restoring configuration snapshot", "target", target)

		if err := tofee.RestoreSnapshot(ctx, target, input.Snapshot); err != nil {
			return nil, fmt.Errorf("restore configuration snapshot: %w", err)
		}

		return result, nil
	}

	logger.Debug("Copying files to temp directory", "target", result.Dir, "source", input.FilePath)
	if err := os.CopyFS(target, os.DirFS(input.FilePath)); err != nil {
		logger.Error("Error copying files", "target", target, "source", input.FilePath)
		return nil, err
	}

	if len(input.DependencyLock) > 0 {
		lockPath := filepath.Join(target, tofu.DependencyLockFile)

		if err := os.WriteFile(lockPath, input.DependencyLock, 0o600); err != nil {
			return nil, fmt.Errorf("error restoring dependency lock file: %w", err)
		}
	}

	logger.Debug("Removing .terraform directory")
	tfDir := filepath.Join(target, tofu.DataDirectory)
	if err := os.RemoveAll(tfDir); err != nil {
		return nil, fmt.Errorf("error remving .terraform directory: %w", err)
	}

	logger.Debug("Removing any terraform state files")
	tfStateFiles := filepath.Join(target, tofu.StateFile+"*")
	if err := a.deleteMatchingFiles(tfStateFiles); err != nil {
		return nil, fmt.Errorf("error deleting .terraform state files: %w", err)
	}

	logger.Debug("Copying override file", "dir", target)
	if err := tofee.WriteOverrideFiles(target); err != nil {
		logger.Error("Error writing override files", "error", err)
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
