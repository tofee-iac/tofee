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

	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

const GetLockIDQuery = "getLockID"

func (a *Activities) unlock(ctx context.Context, workflowID, workingDir string, output *commandOutput) error {
	logger := activity.GetLogger(ctx)
	info := activity.GetInfo(ctx)

	if info.Attempt <= 1 {
		return nil
	}

	logger.Info("Releasing state lock", "attempt", info.Attempt)

	result, err := activity.GetClient(ctx).QueryWorkflow(ctx, workflowID, "", GetLockIDQuery)
	if err != nil {
		return fmt.Errorf("query state lock: %w", err)
	}

	var lockID string
	if err := result.Get(&lockID); err != nil {
		return fmt.Errorf("decode state lock ID: %w", err)
	}

	if lockID == "" {
		return nil
	}

	workspaceName, err := tofee.GetWorkspaceNameFromWorkflowID(workflowID)
	if err != nil {
		return err
	}

	logger.Info("Recovering state lock before retry", "lockId", lockID, "attempt", info.Attempt)

	err = a.tf.Unlock(ctx, workspaceName, workingDir, lockID, output.Stdout, output.Stderr)
	if errors.Is(err, tofu.ErrInvalidLockID) {
		return temporal.NewNonRetryableApplicationError(
			"State lock ID no longer matches. Automatic recovery has stopped.",
			tofee.TypeInvalidLockID,
			err,
		)
	}

	return err
}
