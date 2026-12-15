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
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed embed/tofee_override.tf
var tofeeOverride []byte

func WriteOverrideFiles(target string) error {
	overridePath, err := tofeeOverridePath(target)
	if err != nil {
		return err
	}

	if err := os.WriteFile(overridePath, tofeeOverride, 0o600); err != nil {
		return fmt.Errorf("error writing tofee override: %w", err)
	}

	return nil
}

func tofeeOverridePath(dir string) (string, error) {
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
		"cannot sort tofee override after %q using a z prefix",
		last,
	)
}
