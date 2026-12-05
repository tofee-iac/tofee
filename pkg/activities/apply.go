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
	"fmt"
	"os"
	"path/filepath"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

type ApplyInput struct {
	Destroy       bool   `json:"destroy,omitempty"`
	Dir           string `json:"directory"`
	PlanFile      string `json:"planFile"`
	Plan          []byte `json:"plan,omitempty"`
	WorkspaceName string `json:"workspaceName"`
}

func (a *Activities) Apply(ctx context.Context, input *ApplyInput) (tofu.UIEvents, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Applying workspace")

	var planFile string
	if len(input.Plan) > 0 {
		planFile = filepath.Join(input.Dir, "tofee.tfplan")

		if err := os.WriteFile(planFile, input.Plan, 0o600); err != nil {
			return nil, fmt.Errorf("error writing saved plan: %w", err)
		}
	}

	events, err := a.tf.Apply(
		ctx,
		input.WorkspaceName,
		input.Dir,
		planFile,
		input.Destroy,
		os.Stdout,
		os.Stderr,
	)
	if err != nil {
		logger.Error("Error applying workspace", "error", err)
		message := "OpenTofu apply failed. Some resources may have changed."
		if input.Destroy {
			message = "OpenTofu destroy failed. Some resources may have changed."
		}

		return nil, temporal.NewApplicationErrorWithCause(
			message,
			tofee.TypeApplyFailed,
			err,
			tofee.ApplyFailureDetails{
				Events: events,
			},
		)
	}

	return events, nil
}
