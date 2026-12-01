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

	tofeeerrors "github.com/tofee-iac/tofee/pkg/errors"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
)

const GetPlanQuery = "getPlan"

const PlanFile = "plan"

type GetPlanInput struct {
	PlanID string `json:"planId"`
}

type GetPlanResult struct {
	DependencyLock []byte     `json:"dependencyLock"`
	ExecutionDir   string     `json:"executionDir"`
	FilePath       string     `json:"filePath"`
	IsReady        bool       `json:"isReady"`
	Plan           []byte     `json:"plan,omitempty"`
	PlanFile       string     `json:"planFile,omitempty"`
	RevisionID     *uuid.UUID `json:"revisionId"`
	WorkspaceName  string     `json:"workspaceName"`
}

func (a *Activities) GetPlan(ctx context.Context, input *GetPlanInput) (*GetPlanResult, error) {
	if input == nil || input.PlanID == "" {
		return nil, temporal.NewNonRetryableApplicationError(
			"plan ID is required",
			tofeeerrors.TypeInvalidPlanID,
			nil,
		)
	}

	c := activity.GetClient(ctx)

	response, err := c.QueryWorkflowWithOptions(
		ctx,
		&client.QueryWorkflowWithOptionsRequest{
			WorkflowID:           input.PlanID,
			QueryType:            GetPlanQuery,
			QueryRejectCondition: enums.QUERY_REJECT_CONDITION_NOT_OPEN,
		},
	)
	if err != nil {
		if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
			return nil, temporal.NewNonRetryableApplicationError(
				"plan not found",
				tofeeerrors.TypePlanNotFound,
				err,
			)
		}

		return nil, fmt.Errorf("error querying plan %q: %w", input.PlanID, err)
	}

	if response.QueryRejected != nil {
		return nil, temporal.NewNonRetryableApplicationError(
			"plan workflow is no longer running",
			tofeeerrors.TypePlanUnavailable,
			nil,
		)
	}

	var result GetPlanResult
	if err := response.QueryResult.Get(&result); err != nil {
		return nil, fmt.Errorf("error decoding plan %q: %w", input.PlanID, err)
	}

	if !result.IsReady {
		return nil, temporal.NewApplicationError("plan is not ready", tofeeerrors.TypePlanNotReady)
	}
	if len(result.Plan) == 0 {
		return nil, temporal.NewNonRetryableApplicationError(
			"saved plan is empty", tofeeerrors.TypeInvalidPlan, nil,
		)
	}

	return &result, nil
}
