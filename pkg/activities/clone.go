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

package activities

import (
	"context"
	"os"

	"go.temporal.io/sdk/activity"
)

type CloneInput struct {
	FilePath string `json:"filePath"`
}

type CloneResult struct {
	Dir string `json:"directory"`
}

func (a *Activities) Clone(ctx context.Context, input *CloneInput) (*CloneResult, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Cloning workspace", "filePath", input.FilePath)

	logger.Debug("Creating temporary directory")
	target, err := os.MkdirTemp("", "toforal")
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

	return result, nil
}
