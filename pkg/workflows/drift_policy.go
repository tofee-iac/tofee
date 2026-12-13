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

package workflows

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/utils"
	"go.temporal.io/sdk/workflow"
)

type DriftPolicy struct {
	DriftInput

	Jitter   time.Duration `json:"jitter"`
	Schedule string        `json:"schedule"`
}

func (p *DriftPolicy) Validate() error {
	if p.Jitter < 0 {
		return fmt.Errorf("drift jitter must not be negative")
	}

	if strings.TrimSpace(p.Schedule) == "" {
		return fmt.Errorf("drift schedule is required")
	}

	return p.DriftInput.Validate()
}

func registerStackWorkflowDriftListeners(ctx workflow.Context, state *stackState) error {
	if err := workflow.SetQueryHandler(
		ctx,
		StackWorkflowReadDriftQuery,
		func() (*DriftPolicy, error) {
			return state.DriftPolicy, nil
		},
	); err != nil {
		return fmt.Errorf("register drift policy query: %w", err)
	}

	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowConfigureDriftUpdate,
		func(ctx workflow.Context, policy *DriftPolicy) error {
			return stackWorkflowConfigureDriftHandler(ctx, state, policy)
		},
		workflow.UpdateHandlerOptions{
			Validator: func(_ workflow.Context, policy *DriftPolicy) error {
				return validateDriftPolicyChange(state, policy)
			},
		},
	); err != nil {
		return fmt.Errorf("register drift policy update: %w", err)
	}

	return nil
}

func stackWorkflowConfigureDriftHandler(ctx workflow.Context, state *stackState, input *DriftPolicy) error {
	if err := validateDriftPolicyChange(state, input); err != nil {
		return err
	}

	info := workflow.GetInfo(ctx)
	workflowID := info.WorkflowExecution.ID

	logger := workflow.GetLogger(ctx)
	logger.Info("Drift policy change accepted", "enabled", input != nil)
	state.DriftPolicyUpdating = true
	defer func() {
		state.DriftPolicyUpdating = false
	}()

	var policy *DriftPolicy
	if input != nil {
		value := *input
		value.NotifyTargets = slices.Clone(input.NotifyTargets)

		workspaceName, err := GetWorkspaceNameFromWorkflowID(workflowID)
		if err != nil {
			return err
		}
		value.WorkspaceName = workspaceName

		policyID, err := utils.UUID(ctx)
		if err != nil {
			return fmt.Errorf("generate drift policy ID: %w", err)
		}
		value.PolicyID = policyID.String()

		policy = &value
	}

	if err := updateStackDriftSchedule(ctx, policy); err != nil {
		logger.Error("Drift schedule change failed; retaining previous policy", "error", err)
		return err
	}

	state.DriftPolicy = policy
	if policy == nil {
		logger.Info("Drift detection disabled")
	} else {
		logger.Info(
			"Drift policy configured",
			"policyId", policy.PolicyID,
			"mode", policy.Mode,
			"schedule", policy.Schedule,
			"jitter", policy.Jitter,
			"notifyTargets", policy.NotifyTargets,
		)
	}
	return nil
}

func updateStackDriftSchedule(ctx workflow.Context, policy *DriftPolicy) error {
	info := workflow.GetInfo(ctx)

	input := activities.DriftScheduleInput{
		WorkflowID:   info.WorkflowExecution.ID,
		WorkflowName: WorkflowNameDrift,
		TaskQueue:    info.TaskQueueName,
	}

	if policy != nil {
		argument, err := json.Marshal(policy.DriftInput)
		if err != nil {
			return fmt.Errorf("encode drift workflow input: %w", err)
		}

		input.Schedule = policy.Schedule
		input.Argument = argument
		input.Jitter = policy.Jitter
	}

	retryPolicy := (CommonRetryPolicy{}).RetryPolicy()
	if policy != nil {
		retryPolicy = policy.RetryPolicy()
	}

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         retryPolicy,
		WaitForCancellation: true,
	})

	if err := workflow.ExecuteActivity(ctx, a.SetDriftSchedule, input).Get(ctx, nil); err != nil {
		return fmt.Errorf("update drift schedule: %w", err)
	}

	return nil
}

func validateDriftPolicyChange(state *stackState, policy *DriftPolicy) error {
	if state.DeleteRequested {
		return ErrDeleteInProgress
	}
	if state.DriftPolicyUpdating {
		return fmt.Errorf("drift policy is already being updated")
	}
	if policy != nil {
		return policy.Validate()
	}

	return nil
}
