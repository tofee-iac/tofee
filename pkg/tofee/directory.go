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
	"regexp"
	"strings"

	"github.com/rs/zerolog/log"
)

const (
	DefaultWorkspaceName = "default"
	WorkspaceFileName    = "workspace"
)

var dataDir = ".tofee"

var workspaceNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func ClearWorkspaceName() error {
	dir, err := TofeeDirPath()
	if err != nil {
		return fmt.Errorf("get tofee directory path: %w", err)
	}

	if err := os.Remove(filepath.Join(dir, WorkspaceFileName)); err != nil &&
		!os.IsNotExist(err) {
		return fmt.Errorf("remove workspace selection: %w", err)
	}

	return nil
}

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

func FormatWorkspaceName(name string) string {
	return strings.TrimSpace(name)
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
			log.Debug().Str("workspace", DefaultWorkspaceName).Msg("No local selection found; using default workspace")
			return DefaultWorkspaceName, nil
		}
		return "", fmt.Errorf("read workspace file: %w", err)
	}

	name := strings.TrimSpace(string(data))
	if err := ValidateWorkspaceName(name); err != nil {
		return "", err
	}
	log.Debug().Str("workspace", name).Msg("Read selected workspace")
	return name, nil
}

func SetTofeePath(dir string) error {
	if dir == "" {
		return fmt.Errorf("data directory must not be empty")
	}

	absolutePath, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolve tofee data directory: %w", err)
	}

	dataDir = absolutePath
	return nil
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
	return filepath.Abs(dataDir)
}

func ValidateWorkspaceName(name string) error {
	if !workspaceNamePattern.MatchString(name) {
		return fmt.Errorf(
			"invalid workspace name %q: use only letters, numbers, underscores and hyphens",
			name,
		)
	}
	return nil
}
