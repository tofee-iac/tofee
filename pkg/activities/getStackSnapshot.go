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
	"uuid"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
)

const GetSnapshotQuery = "getSnapshot"

type GetStackSnapshotResult struct {
	VariableEnvironment map[string]string   `json:"variableEnvironment"`
	Snapshot            []byte              `json:"snapshot"`
	RevisionID          *uuid.UUID          `json:"revisionId"`
	RunID               string              `json:"runId"`
	Variables           tofu.VariableInputs `json:"variables,omitempty"`
}

func (a *Activities) GetStackSnapshot(ctx context.Context, workflowID string) (*GetStackSnapshotResult, error) {
	c := activity.GetClient(ctx)

	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	response, err := c.QueryWorkflowWithOptions(ctx, &client.QueryWorkflowWithOptionsRequest{
		WorkflowID:           workflowID,
		QueryType:            GetSnapshotQuery,
		QueryRejectCondition: enums.QUERY_REJECT_CONDITION_NOT_OPEN,
	})
	if err != nil {
		if _, missing := errors.AsType[*serviceerror.NotFound](err); missing {
			return nil, temporal.NewNonRetryableApplicationError(
				"Workspace does not exist",
				tofee.TypeWorkspaceUnavailable,
				err,
			)
		}

		return nil, fmt.Errorf("query workspace state: %w", err)
	}

	if response.QueryRejected != nil {
		return nil, temporal.NewNonRetryableApplicationError(
			"Workspace is no longer running",
			tofee.TypeWorkspaceUnavailable,
			nil,
		)
	}

	var result GetStackSnapshotResult
	if err := response.QueryResult.Get(&result); err != nil {
		return nil, fmt.Errorf("decode workspace snapshot: %w", err)
	}

	if len(result.Snapshot) == 0 {
		return nil, temporal.NewNonRetryableApplicationError(
			"Workspace has no successfully applied configuration snapshot",
			tofee.TypeSnapshotUnavailable,
			nil,
		)
	}

	if result.RevisionID == nil {
		return nil, temporal.NewNonRetryableApplicationError(
			"Workspace has no revision ID set",
			tofee.TypeRevisionIDNotSet,
			nil,
		)
	}

	return &result, nil
}
