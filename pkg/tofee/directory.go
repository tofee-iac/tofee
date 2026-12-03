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

package tofee

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog/log"
)

const (
	DefaultWorkspaceName = "default"
	WorkspaceFileName    = "workspace"
)

func EnsureTofeeDir() error {
	dir, err := TofeeDirPath()
	if err != nil {
		return fmt.Errorf("get tofee directory path: %w", err)
	}

	log.Debug().Str("dir", dir).Msg("Ensuring .tofee directory exists")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create .tofee directory: %w", err)
		}
	}

	return nil
}

func GetWorkspaceName() (string, error) {
	dir, err := TofeeDirPath()
	if err != nil {
		return "", fmt.Errorf("get tofee directory path: %w", err)
	}

	workspaceFilePath := filepath.Join(dir, WorkspaceFileName)
	log.Debug().Str("file", workspaceFilePath).Msg("Reading workspace name from file")

	data, err := os.ReadFile(workspaceFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultWorkspaceName, nil
		}
		return "", fmt.Errorf("read workspace file: %w", err)
	}

	return strings.TrimSpace(string(data)), nil
}

func SetWorkspaceName(name string) error {
	dir, err := TofeeDirPath()
	if err != nil {
		return fmt.Errorf("get tofee directory path: %w", err)
	}

	workspaceFilePath := filepath.Join(dir, WorkspaceFileName)
	log.Debug().Str("file", workspaceFilePath).Str("workspace", name).Msg("Writing workspace name to file")

	if err := os.WriteFile(workspaceFilePath, []byte(name), 0o600); err != nil {
		return fmt.Errorf("write workspace file: %w", err)
	}

	return nil
}

func TofeeDirPath() (string, error) {
	root, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get current working directory: %w", err)
	}

	dir := filepath.Join(root, ".tofee")

	return dir, nil
}
