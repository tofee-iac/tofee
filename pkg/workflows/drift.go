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
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/utils"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type DriftMode string

const (
	DriftModeAlert DriftMode = "alert"
	DriftModeFix   DriftMode = "fix"
)

type DriftPolicy struct {
	CommonInput

	AlertDestinations []string  `json:"alertDestinations,omitempty"`
	Schedule          string    `json:"schedule"`
	Mode              DriftMode `json:"mode"`
	Version           string    `json:"version"`
}

func (p *DriftPolicy) Validate() error {
	if err := p.CommonInput.Validate(); err != nil {
		return err
	}

	if strings.TrimSpace(p.Schedule) == "" {
		return fmt.Errorf("schedule is required")
	}

	switch p.Mode {
	case DriftModeAlert:
		if len(p.AlertDestinations) == 0 {
			return fmt.Errorf("alert mode requires at least one alert destination")
		}
	case DriftModeFix:
	default:
		return fmt.Errorf("unsupported drift mode: %q", p.Mode)
	}

	for _, destination := range p.AlertDestinations {
		if strings.TrimSpace(destination) == "" {
			return fmt.Errorf("alert destinations must not be empty")
		}
	}

	return nil
}

func DriftWorkflow(ctx workflow.Context, policy *DriftPolicy) error {
	return nil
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

	state.DriftPolicyUpdating = true
	defer func() {
		state.DriftPolicyUpdating = false
	}()

	var policy *DriftPolicy
	if input != nil {
		// Policy
		value := *input
		value.AlertDestinations = slices.Clone(input.AlertDestinations)

		version, err := utils.UUID(ctx)
		if err != nil {
			return err
		}
		value.Version = version.String()
		policy = &value
	} else {
		// No policy provided - treat as a "disable" request
		state.DriftPolicy = nil
	}

	if err := updateStackDriftSchedule(ctx, policy); err != nil {
		return err
	}

	state.DriftPolicy = policy

	return nil
}

func updateStackDriftSchedule(ctx workflow.Context, policy *DriftPolicy) error {
	info := workflow.GetInfo(ctx)

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    DefaultRetryInterval,
			BackoffCoefficient: DefaultRetryBackoff,
			MaximumInterval:    DefaultRetryMaxInterval,
			MaximumAttempts:    DefaultMaxAttempts,
		},
		WaitForCancellation: true,
	})

	input := activities.DriftScheduleInput{
		TaskQueue:    TaskQueue,
		WorkflowID:   info.WorkflowExecution.ID,
		WorkflowName: WorkflowNameDrift,
	}
	if policy != nil {
		input.Schedule = policy.Schedule
	}

	if err := workflow.ExecuteActivity(ctx, a.SetDriftSchedule, input).Get(ctx, nil); err != nil {
		return fmt.Errorf("update workflow drift schedule: %w", err)
	}

	return nil
}

func validateDriftPolicyChange(state *stackState, policy *DriftPolicy) error {
	if state.DeleteRequested {
		return ErrDeleteInProgress
	}
	if state.DriftPolicyUpdating {
		return fmt.Errorf("a drift policy update is already running")
	}

	if policy != nil {
		return policy.Validate()
	}

	return nil
}
