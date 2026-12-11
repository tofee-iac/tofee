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
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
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
	tofee.CommonInput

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

type DriftWorkspace struct {
	RunID  string       `json:"runId"`
	Policy *DriftPolicy `json:"policy"`
}

type DriftResult struct {
	PlanID     string `json:"planId,omitempty"`
	Drifted    bool   `json:"drifted"`
	HasChanges bool   `json:"hasChanges"`
	Fixed      bool   `json:"fixed"`
	Skipped    string `json:"skipped,omitempty"`
}

type DriftUpdateTarget struct {
	WorkflowID string `json:"workflowId"`
	RunID      string `json:"runId"`
	UpdateID   string `json:"updateId"`
}

func DriftWorkflow(ctx workflow.Context, workflowID string) (*DriftResult, error) {
	info := workflow.GetInfo(ctx)
	runID := info.WorkflowExecution.RunID

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 24 * time.Hour,
		HeartbeatTimeout:    time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: tofee.DefaultMaxAttempts},
		WaitForCancellation: true,
	})

	var workspace *DriftWorkspace
	if err := workflow.ExecuteActivity(
		ctx, ActivityDriftReadWorkspace, workflowID,
	).Get(ctx, &workspace); err != nil {
		return nil, fmt.Errorf("read drift workspace: %w", err)
	}

	if workspace == nil || workspace.Policy == nil {
		return &DriftResult{Skipped: "Workspace unavailable or drift disabled"}, nil
	}

	policy := workspace.Policy
	if err := policy.Validate(); err != nil {
		return nil, err
	}

	updateID := fmt.Sprintf("%s:plan", runID)

	target := DriftUpdateTarget{
		WorkflowID: workflowID,
		RunID:      workspace.RunID,
		UpdateID:   updateID,
	}

	var plan *PlanResult
	if err := workflow.ExecuteActivity(ctx, ActivityDriftPlan, target, PlanInput{
		CommonInput: policy.CommonInput,
	}).Get(ctx, &plan); err != nil {
		return nil, fmt.Errorf("plan drift check: %w", err)
	}

	result := &DriftResult{
		HasChanges: plan.HasChanges,
		Drifted: slices.ContainsFunc(plan.Events, func(event tofu.UIEvent) bool {
			return event.Type == "resource_drift"
		}),
	}
	if plan.HasChanges {
		result.PlanID = plan.WorkflowID
	}

	if !result.Drifted {
		return result, nil
	}

	if policy.Mode == DriftModeFix && result.HasChanges {
		target.UpdateID = fmt.Sprintf("%s:apply", runID)

		var applied *ApplyResult
		if err := workflow.ExecuteActivity(
			ctx,
			ActivityDriftApply,
			target,
			ApplyInput{
				CommonInput:        policy.CommonInput,
				PlanID:             plan.WorkflowID,
				DriftPolicyVersion: policy.Version,
			},
		).Get(ctx, &applied); err != nil {
			if driftPolicyChanged(err) {
				result.Skipped = "Drift policy changed before remediation"
				return result, nil
			}

			return nil, fmt.Errorf("apply drift remediation: %w", err)
		}

		result.Fixed = true
	}

	if err := publishDriftAlerts(ctx, policy, workflowID, plan, result); err != nil {
		return nil, err
	}

	return result, nil
}

func driftPolicyChanged(err error) bool {
	for current := err; current != nil; current = errors.Unwrap(current) {
		if appErr, ok := current.(*temporal.ApplicationError); ok &&
			appErr.Type() == TypeDriftPolicyChanged {
			return true
		}
	}

	return false
}

func publishDriftAlerts(
	ctx workflow.Context,
	policy *DriftPolicy,
	workflowID string,
	plan *PlanResult,
	result *DriftResult,
) error {
	info := workflow.GetInfo(ctx)
	runID := info.WorkflowExecution.RunID

	alertType := tofee.DriftAlertDetected
	if result.Fixed {
		alertType = tofee.DriftAlertFixed
	}

	alert := tofee.DriftAlert{
		ID:            fmt.Sprintf("%s:%s", runID, alertType),
		Type:          alertType,
		Time:          workflow.Now(ctx),
		WorkflowID:    workflowID,
		PlanID:        result.PlanID,
		PolicyVersion: policy.Version,
		HasChanges:    result.HasChanges,
	}

	for _, event := range plan.Events {
		if event.Type == "change_summary" && event.Changes != nil {
			alert.Added = event.Changes.Add
			alert.Changed = event.Changes.Change
			alert.Removed = event.Changes.Remove
		}
	}

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         policy.RetryPolicy(),
		WaitForCancellation: true,
	})

	futures := make([]workflow.Future, 0, len(policy.AlertDestinations))
	for _, destination := range policy.AlertDestinations {
		futures = append(futures, workflow.ExecuteActivity(ctx, destination, alert))
	}

	var errs []error
	for i, future := range futures {
		if err := future.Get(ctx, nil); err != nil {
			errs = append(errs, fmt.Errorf(
				"deliver drift alert to %q: %w",
				policy.AlertDestinations[i],
				err,
			))
		}
	}

	return errors.Join(errs...)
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
			InitialInterval:    tofee.DefaultRetryInterval,
			BackoffCoefficient: tofee.DefaultRetryBackoff,
			MaximumInterval:    tofee.DefaultRetryMaxInterval,
			MaximumAttempts:    tofee.DefaultMaxAttempts,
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
