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

	"github.com/tofee-iac/tofee/pkg/utils"
	"go.temporal.io/sdk/activity"
)

type InitInput struct {
	Dir           string `json:"directory"`
	WorkspaceName string `json:"workspaceName"`
}

func (a *Activities) Init(ctx context.Context, input *InitInput) error {
	logger := activity.GetLogger(ctx)
	logger.Info("Initialising workspace", "directory", input.Dir)

	streams, err := utils.NewStreamLogger(ctx)
	if err != nil {
		return err
	}

	if err := a.tf.Init(ctx, input.WorkspaceName, input.Dir, streams.Stdout, streams.Stderr); err != nil {
		logger.Error("Error initialising workspace", "error", err)
		return err
	}

	return nil
}
