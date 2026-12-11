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
	"time"

	"github.com/tofee-iac/tofee/pkg/activities"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type DriftMode string

const (
	DriftModeApply  DriftMode = "apply"
	DriftModeNotify DriftMode = "notify"
)

var driftModes = map[DriftMode]struct{}{
	DriftModeApply:  {},
	DriftModeNotify: {},
}

func ParseDriftMode(t string) (DriftMode, error) {
	normalised := DriftMode(t)

	if _, ok := driftModes[normalised]; ok {
		return normalised, nil
	}

	return "", fmt.Errorf(
		"invalid drift mode %q (must be %q or %q)",
		t,
		DriftModeApply,
		DriftModeNotify,
	)
}

type DriftInput struct {
	CommonTimeout
	CommonRetryPolicy

	WorkspaceName string   `json:"workspace"`
	Mode          string   `json:"mode"`
	NotifyTargets []string `json:"notifyTargets"`
}

func (d *DriftInput) Validate() error {
	if err := d.CommonTimeout.Validate(); err != nil {
		return err
	}
	if err := d.CommonRetryPolicy.Validate(); err != nil {
		return err
	}

	if d.WorkspaceName == "" {
		return fmt.Errorf("workspace name is required")
	}

	mode, err := ParseDriftMode(d.Mode)
	if err != nil {
		return err
	}

	if mode == DriftModeNotify {
		if len(d.NotifyTargets) == 0 {
			return fmt.Errorf("notify targets require in notify mode")
		}
		for k, t := range d.NotifyTargets {
			if t == "" {
				return fmt.Errorf("empty notify target found as position %d", k)
			}
		}
	}

	return nil
}

type DriftResult struct {
	WorkspaceName string `json:"workspace"`
	WorkspaceID   string `json:"workspaceId"`
}

func DriftWorkflow(ctx workflow.Context, input *DriftInput) (*DriftResult, error) {
	// Validate
	if input == nil {
		return nil, fmt.Errorf("drift input not provided")
	}

	if err := input.Validate(); err != nil {
		return nil, fmt.Errorf("drift input data invalid: %w", err)
	}

	mode, err := ParseDriftMode(input.Mode)
	if err != nil {
		return nil, err
	}

	// Get the latest snapshot from the workspace
	info := workflow.GetInfo(ctx)
	logger := workflow.GetLogger(ctx)
	workspaceID := GetWorkflowIDFromWorkspaceName(input.WorkspaceName)

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: input.GetTimeout(),
		HeartbeatTimeout:    time.Minute,
		RetryPolicy:         input.RetryPolicy(),
		WaitForCancellation: true,
	})

	logger.Debug("Get the latest snapshot from the stack workflow", "workspaceId", workspaceID)
	var snapshot []byte
	if err := workflow.ExecuteActivity(ctx, a.GetStackSnapshot, workspaceID).Get(ctx, &snapshot); err != nil {
		return nil, fmt.Errorf("get drift configuration snapshot: %w", err)
	}

	logger.Debug("Clone the snapshot to disk", "workspaceId", workspaceID)
	var cloned *activities.CloneResult
	if err := workflow.ExecuteActivity(ctx, a.Clone, activities.CloneInput{
		Snapshot: snapshot,
	}).Get(ctx, &cloned); err != nil {
		return nil, fmt.Errorf("restore drift configuration snapshot: %w", err)
	}
	defer pruneCloneDirectory(ctx, cloned.Dir)

	logger.Debug("Initialise the TF directory", "workspaceId", workspaceID)
	if err := workflow.ExecuteActivity(
		ctx,
		a.Init,
		activities.InitInput{
			Dir:         cloned.Dir,
			OperationID: info.WorkflowExecution.RunID,
			WorkflowID:  workspaceID,
		},
	).Get(ctx, nil); err != nil {
		return nil, fmt.Errorf("initialise drift configuration: %w", err)
	}

	// Run the plan

	// Check for drift

	// Apply or notify the changes
	switch mode {
	case DriftModeApply:
	case DriftModeNotify:
		if err := driftNotify(ctx, input.NotifyTargets); err != nil {
			return nil, err
		}
	}

	// @todo(sje): remove stubbed data
	return &DriftResult{
		WorkspaceName: input.WorkspaceName,
		WorkspaceID:   workspaceID,
	}, nil
}

func driftNotify(ctx workflow.Context, targets []string) error {
	logger := workflow.GetLogger(ctx)

	notifyCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    5 * time.Second,
			MaximumAttempts:    5,
		},
	})

	type future struct {
		activity string
		future   workflow.Future
	}

	futures := make([]future, len(targets))

	// Even though they're short, run notification activities in parallel
	for i, item := range targets {
		logger.Debug("Starting notification activity", "activity", item)

		futures[i] = future{
			activity: item,
			future: workflow.ExecuteActivity(notifyCtx, item, &activities.NotifyInput{
				Name: "simon",
			}),
		}
	}

	for _, item := range futures {
		if err := item.future.Get(notifyCtx, nil); err != nil {
			logger.Error("Notification activity failed", "activity", item.activity, "error", err)
			return err
		}
		logger.Debug("Notification activity completed", "activity", item.activity)
	}

	return nil
}
