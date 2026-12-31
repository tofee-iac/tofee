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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
	"uuid"

	"github.com/tofee-iac/tofee/pkg/activities"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/utils"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/contrib/workflowstreams"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type stackState struct {
	VariableEnvironment     map[string]string   `json:"variableEnvironment"`
	ApplyInProgress         bool                `json:"applyInProgress"`
	ContinueAsNewRequested  bool                `json:"continueAsNewRequested,omitempty"`
	DeleteRequested         bool                `json:"deleteRequested"`
	DriftPolicy             *DriftPolicy        `json:"driftPolicy,omitempty"`
	DriftPolicyUpdating     bool                `json:"driftPolicyUpdating,omitempty"`
	LockInfo                *LockRequest        `json:"tfLock"`
	PlanWorkflowIDs         []string            `json:"planWorkflowIds,omitempty"`
	RevisionID              *uuid.UUID          `json:"revisionId"`
	Snapshot                []byte              `json:"snapshot,omitempty"`
	State                   []byte              `json:"tfState"`
	StateChangedDuringApply bool                `json:"stateChangedDuringApply,omitempty"`
	Variables               tofu.VariableInputs `json:"variables,omitempty"`

	StreamState *workflowstreams.WorkflowStreamState `json:"streamState,omitempty"`
}

type DeleteInput struct {
	Force bool `json:"force,omitempty"`
}

type LockRequest struct {
	ID        string    `json:"ID"`
	Operation string    `json:"Operation"`
	Info      string    `json:"Info"`
	Who       string    `json:"Who"`
	Version   string    `json:"Version"`
	Created   time.Time `json:"Created"`
	Path      string    `json:"Path"`
}

type LockResult struct {
	Acquired     bool         `json:"acquired"`
	ExistingLock *LockRequest `json:"existingLock"`
}

type UnlockResult struct {
	Released bool `json:"released"`
}

type ApplyInput struct {
	CommonInput

	Destroy          bool                            `json:"destroy,omitempty"`
	DriftPolicyID    string                          `json:"driftPolicyId,omitempty"`
	Import           *tofu.ImportInput               `json:"import,omitempty"`
	Move             *tofu.StateMoveInput            `json:"move,omitempty"`
	PlanID           string                          `json:"planId"`
	RefreshStalePlan bool                            `json:"refreshStalePlan,omitempty"`
	Push             *tofu.StatePushInput            `json:"push,omitempty"`
	RemoveAddresses  []string                        `json:"removeAddresses,omitempty"`
	ReplaceProvider  *tofu.StateReplaceProviderInput `json:"replaceProvider,omitempty"`
	Untaint          *tofu.UntaintInput              `json:"untaint,omitempty"`
}

func (i *ApplyInput) Validate() error {
	if i.RefreshStalePlan {
		return i.validateStalePlanRefresh()
	}

	if i.Untaint != nil {
		return i.validateUntaint()
	}

	if i.ReplaceProvider != nil {
		return i.validateStateReplaceProvider()
	}

	if i.Push != nil {
		return i.validateStatePush()
	}

	if i.Move != nil {
		return i.validateStateMove()
	}

	if i.RemoveAddresses != nil {
		return i.validateStateRemoval()
	}

	if i.Import != nil {
		// ChatGPT - we don't validate the lock-timeout so I've removed the "return i.CommonInput.Validate()" bit
		if i.PlanID != "" || i.Destroy || i.DriftPolicyID != "" {
			return fmt.Errorf("import cannot be combined with a saved plan, destroy or automatic drift apply")
		}
		if i.Import.Address == "" || i.Import.ID == "" {
			return fmt.Errorf("import requires a resource address and ID")
		}
	}

	if i.PlanID == "" {
		return i.CommonInput.Validate()
	}

	if err := i.CommonTimeout.Validate(); err != nil {
		return err
	}

	return i.CommonRetryPolicy.Validate()
}

func (i *ApplyInput) validateStalePlanRefresh() error {
	if i.PlanID == "" || i.Destroy || i.DriftPolicyID != "" || i.Import != nil ||
		i.Move != nil || i.Push != nil || i.RemoveAddresses != nil || i.ReplaceProvider != nil || i.Untaint != nil {
		return fmt.Errorf("refresh-stale-plan requires an ordinary saved-plan apply")
	}

	return i.CommonInput.Validate()
}

func (i *ApplyInput) validateUntaint() error {
	if i.Untaint.Address == "" {
		return fmt.Errorf("untaint requires a resource address")
	}
	if i.PlanID != "" || i.Destroy || i.Import != nil ||
		i.DriftPolicyID != "" || i.Move != nil || i.Push != nil ||
		i.RemoveAddresses != nil || i.ReplaceProvider != nil {
		return fmt.Errorf("untaint cannot be combined with another operation")
	}

	return i.ValidateOptions()
}

func (i *ApplyInput) validateStateReplaceProvider() error {
	if i.ReplaceProvider.From == "" || i.ReplaceProvider.To == "" {
		return fmt.Errorf("provider replacement requires from and to addresses")
	}
	if i.PlanID != "" || i.Destroy || i.Import != nil ||
		i.DriftPolicyID != "" || i.Move != nil || i.Push != nil ||
		i.RemoveAddresses != nil {
		return fmt.Errorf("provider replacement cannot be combined with another operation")
	}

	return i.ValidateOptions()
}

func (i *ApplyInput) validateStateMove() error {
	if i.Move.Source == "" || i.Move.Destination == "" {
		return fmt.Errorf("state move requires source and destination addresses")
	}
	if i.PlanID != "" || i.Destroy || i.Import != nil ||
		i.DriftPolicyID != "" || i.RemoveAddresses != nil {
		return fmt.Errorf("state move cannot be combined with another operation")
	}

	return i.ValidateOptions()
}

func (i *ApplyInput) validateStatePush() error {
	if i.PlanID != "" || i.Destroy || i.Import != nil ||
		i.DriftPolicyID != "" || i.Move != nil || i.RemoveAddresses != nil {
		return fmt.Errorf("state push cannot be combined with another operation")
	}
	if !json.Valid(i.Push.State) {
		return fmt.Errorf("state push requires a valid JSON state document")
	}

	return i.ValidateOptions()
}

func (i *ApplyInput) validateStateRemoval() error {
	if len(i.RemoveAddresses) == 0 {
		return fmt.Errorf("state removal requires at least one address")
	}
	if i.PlanID != "" || i.Destroy || i.Import != nil || i.DriftPolicyID != "" {
		return fmt.Errorf("state removal cannot be combined with another operation")
	}

	if slices.Contains(i.RemoveAddresses, "") {
		return fmt.Errorf("state removal addresses must not be empty")
	}

	return i.ValidateOptions()
}

type ApplyResult struct {
	Events      tofu.UIEvents `json:"events"`
	RefreshOnly bool          `json:"refreshOnly,omitempty"`
}

func GetWorkspaceNameFromWorkflowID(workflowID string) (string, error) {
	return tofee.GetWorkspaceNameFromWorkflowID(workflowID)
}

func GetWorkflowIDFromWorkspaceName(workspaceName string) string {
	return tofee.GetWorkflowIDFromWorkspaceName(workspaceName)
}

func StackStartWorkflowOptions(workspaceName string) client.StartWorkflowOptions {
	workflowID := GetWorkflowIDFromWorkspaceName(workspaceName)

	return client.StartWorkflowOptions{
		ID:                       workflowID,
		TaskQueue:                TaskQueue,
		WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING,
	}
}

func StackWorkflow(ctx workflow.Context, state *stackState) error {
	info := workflow.GetInfo(ctx)

	workflowID := info.WorkflowExecution.ID
	runID := info.WorkflowExecution.RunID

	if state == nil {
		revisionID, err := utils.UUID(ctx)
		if err != nil {
			return fmt.Errorf("error creating revision ID: %w", err)
		}

		state = &stackState{
			RevisionID: revisionID,
		}
	}

	stream, err := workflowstreams.NewWorkflowStream(ctx, state.StreamState)
	if err != nil {
		return fmt.Errorf("create workspace stream: %w", err)
	}

	logger := workflow.GetLogger(ctx)
	logger.Info("Workspace run started", "workspace", workflowID, "runId", runID, "revisionId", state.RevisionID)

	syncStackWorkflowSearchAttributes(ctx, state)

	// Register listeners to plan/apply/delete changes
	if err := registerStackWorkflowListeners(ctx, state, stream); err != nil {
		return err
	}

	logger.Info("Workspace running and awaiting commands", "workspace", workflowID)
	if err := workflow.Await(ctx, func() bool {
		return (state.ContinueAsNewRequested || state.DeleteRequested) &&
			workflow.AllHandlersFinished(ctx)
	}); err != nil {
		return fmt.Errorf("error waiting for workflow to complete: %w", err)
	}

	if state.DeleteRequested {
		// Delete the workspace - this leaves resources running unless an explicit "delete" update received
		logger.Info("Deleting workspace", "workspace", workflowID, "runId", runID)
		return nil
	}

	logger.Info("Continuing as new", "workspace", workflowID, "runId", runID)
	state.ContinueAsNewRequested = false

	return utils.NewStreamContinueAsNewErrorWithOptions(
		ctx,
		stream,
		StackWorkflow,
		workflow.ContinueAsNewErrorOptions{InitialVersioningBehavior: workflow.ContinueAsNewVersioningBehaviorAutoUpgrade},
		func(streamState *workflowstreams.WorkflowStreamState) []any {
			state.StreamState = streamState
			return []any{state}
		},
	)
}

func checkChangeCanBeMade(ctx workflow.Context, state *stackState) error {
	logger := workflow.GetLogger(ctx)

	logger.Debug("Checking if delete has been requested", "isDeleting", state.DeleteRequested)
	if state.DeleteRequested {
		return ErrDeleteInProgress
	}

	logger.Debug("Checking if apply in progress", "isApplying", state.ApplyInProgress)
	if state.ApplyInProgress {
		return ErrApplyInProgress
	}

	return nil
}

func checkStackWorkflowCanBeDeleted(ctx workflow.Context, state *stackState, input *DeleteInput) error {
	if input == nil {
		return temporal.NewNonRetryableApplicationError(
			"Input must not be nil",
			TypeEmptyInput,
			nil,
		)
	}
	if err := checkChangeCanBeMade(ctx, state); err != nil {
		return err
	}

	if state.LockInfo != nil {
		return temporal.NewApplicationError(
			"Workspace state is locked. Wait for the current operation to finish.",
			TypeWorkspaceDeleteBlocked,
		)
	}

	if state.DriftPolicyUpdating {
		return temporal.NewApplicationError(
			"Drift policy is being updated. Try again shortly.",
			TypeWorkspaceDeleteBlocked,
		)
	}

	if input.Force {
		return nil
	}

	hasResources, err := tofu.HasManagedResources(state.State)
	if err != nil {
		return temporal.NewApplicationErrorWithCause(
			"Cannot verify whether the workspace contains managed resources. "+
				"Use --force only if you intend to discard its state.",
			TypeWorkspaceDeleteBlocked,
			err,
		)
	}

	if hasResources {
		return temporal.NewApplicationError(
			"Workspace contains managed resources. Run tofee destroy first, "+
				"or use --force to delete the workspace without destroying its resources.",
			TypeWorkspaceDeleteBlocked,
		)
	}

	return nil
}

func endStackWorkflowStream(ctx workflow.Context, stream *workflowstreams.WorkflowStream) {
	logger := workflow.GetLogger(ctx)

	updateID := workflow.GetCurrentUpdateInfo(ctx).ID

	if err := stream.Topic(tofu.StreamTopic(updateID)).Publish(
		tofu.StreamEvent{End: true},
	); err != nil {
		logger.Warn("Error publishing stream end marker", "error", err)
	}

	trimStackWorkflowStream(ctx, stream)
}

func registerStackWorkflowListeners(ctx workflow.Context, state *stackState, stream *workflowstreams.WorkflowStream) error {
	if err := registerStackWorkflowOperationListeners(ctx, state, stream); err != nil {
		return err
	}

	if err := registerStackWorkflowStateListeners(ctx, state); err != nil {
		return err
	}

	if err := registerStackWorkflowStateQueries(ctx, state); err != nil {
		return err
	}

	if err := registerStackWorkflowDriftListeners(ctx, state); err != nil {
		return err
	}

	if err := registerStackWorkflowPlanRegistration(ctx, state); err != nil {
		return err
	}

	return nil
}

func registerStackWorkflowOperationListeners(ctx workflow.Context, state *stackState, stream *workflowstreams.WorkflowStream) error {
	info := workflow.GetInfo(ctx)
	logger := workflow.GetLogger(ctx)

	workflowID := info.WorkflowExecution.ID
	runID := info.WorkflowExecution.RunID

	logger.Debug("Registering plan listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowPlanUpdate,
		func(ctx workflow.Context, input *PlanInput) (*PlanResult, error) {
			result, err := stackWorkflowPlanUpdateHandler(ctx, state, input)
			endStackWorkflowStream(ctx, stream)
			return result, err
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context, input *PlanInput) error {
				return stackWorkflowPlanUpdateValidator(ctx, state, input)
			},
		},
	); err != nil {
		return fmt.Errorf("error registering plan handler: %w", err)
	}

	logger.Debug("Registering apply listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowApplyUpdate,
		func(ctx workflow.Context, input *ApplyInput) (*ApplyResult, error) {
			result, err := stackWorkflowApplyUpdateHandler(ctx, state, input)
			endStackWorkflowStream(ctx, stream)

			if state.ContinueAsNewRequested {
				stream.DetachPollers()
			}

			return result, err
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context, input *ApplyInput) error {
				return stackWorkflowApplyUpdateValidator(ctx, state, input)
			},
		},
	); err != nil {
		return fmt.Errorf("error registering apply handler: %w", err)
	}

	logger.Debug("Registering delete listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowDeleteUpdate,
		func(ctx workflow.Context, input *DeleteInput) error {
			if err := stackWorkflowDeleteUpdateHandler(ctx, state, input); err != nil {
				return err
			}

			stream.DetachPollers()
			return nil
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context, input *DeleteInput) error {
				if err := checkStackWorkflowCanBeDeleted(ctx, state, input); err != nil {
					return err
				}
				return nil
			},
		},
	); err != nil {
		return fmt.Errorf("error registering delete handler: %w", err)
	}

	return nil
}

func registerStackWorkflowPlanRegistration(ctx workflow.Context, state *stackState) error {
	if err := workflow.SetUpdateHandler(
		ctx,
		StackWorkflowRegisterPlanUpdate,
		func(_ workflow.Context, planID string, revisionID *uuid.UUID) error {
			if state.DeleteRequested {
				return temporal.NewNonRetryableApplicationError(
					"Workspace is closing",
					tofee.TypeWorkspaceUnavailable,
					nil,
				)
			}

			if planID == "" || revisionID == nil || state.RevisionID == nil ||
				revisionID.Compare(*state.RevisionID) != 0 {
				return temporal.NewNonRetryableApplicationError(
					"Plan is stale or invalid",
					tofee.TypeInvalidPlan,
					nil,
				)
			}

			if !slices.Contains(state.PlanWorkflowIDs, planID) {
				state.PlanWorkflowIDs = append(state.PlanWorkflowIDs, planID)
			}

			return nil
		},
	); err != nil {
		return fmt.Errorf("register plan registration handler: %w", err)
	}

	return nil
}

func registerStackWorkflowStateListeners(ctx workflow.Context, state *stackState) error {
	info := workflow.GetInfo(ctx)
	logger := workflow.GetLogger(ctx)

	workflowID := info.WorkflowExecution.ID
	runID := info.WorkflowExecution.RunID

	logger.Debug("Registering delete state listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetUpdateHandler(
		ctx,
		StackWorkflowDeleteStateUpdate,
		func(ctx workflow.Context) (bool, error) {
			return stackWorkflowDeleteStateUpdateHandler(ctx, state)
		},
	); err != nil {
		return fmt.Errorf("error registering delete state handler: %w", err)
	}

	logger.Debug("Registering lock state listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowLockStateUpdate,
		func(ctx workflow.Context, lock *LockRequest) (*LockResult, error) {
			return stackWorkflowLockStateUpdateHandler(ctx, state, lock)
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context, lock *LockRequest) error {
				if lock == nil || lock.ID == "" {
					return fmt.Errorf("lock id is required")
				}
				return nil
			},
		},
	); err != nil {
		return fmt.Errorf("error registering lock state handler: %w", err)
	}

	logger.Debug("Registering unlock state listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowUnlockStateUpdate,
		func(ctx workflow.Context, lock *LockRequest) (*UnlockResult, error) {
			return stackWorkflowUnlockStateUpdateHandler(ctx, state, lock)
		},
		workflow.UpdateHandlerOptions{
			Validator: func(_ workflow.Context, lock *LockRequest) error {
				if lock == nil || lock.ID == "" {
					return fmt.Errorf("lock ID is required")
				}
				return nil
			},
		},
	); err != nil {
		return fmt.Errorf("error registering unlock state handler: %w", err)
	}

	logger.Debug("Registering write state listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetUpdateHandlerWithOptions(
		ctx,
		StackWorkflowWriteStateUpdate,
		func(ctx workflow.Context, newState []byte, lockID string) (bool, error) {
			return stackWorkflowWriteStateUpdateHandler(ctx, state, newState, lockID)
		},
		workflow.UpdateHandlerOptions{},
	); err != nil {
		return fmt.Errorf("error registering write state handler: %w", err)
	}

	return nil
}

func registerStackWorkflowStateQueries(ctx workflow.Context, state *stackState) error {
	info := workflow.GetInfo(ctx)
	logger := workflow.GetLogger(ctx)

	workflowID := info.WorkflowExecution.ID
	runID := info.WorkflowExecution.RunID

	logger.Debug("Registering lock ID listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetQueryHandler(
		ctx,
		StackWorkflowGetLockIDQuery,
		func() (string, error) {
			return stackWorkflowGetLockIDQueryHandler(state)
		},
	); err != nil {
		return fmt.Errorf("error registering lock ID handler: %w", err)
	}

	logger.Debug("Registering read state listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetQueryHandler(
		ctx,
		StackWorkflowReadStateQuery,
		func() ([]byte, error) {
			return stackWorkflowReadStateQueryHandler(state)
		},
	); err != nil {
		return fmt.Errorf("error registering read state handler: %w", err)
	}

	logger.Debug("Registering get snapshot listener", "workspace", workflowID, "runId", runID)
	if err := workflow.SetQueryHandler(
		ctx,
		StackWorkflowGetSnapshotQuery,
		func() (*activities.GetStackSnapshotResult, error) {
			return &activities.GetStackSnapshotResult{
				RevisionID:          state.RevisionID,
				Snapshot:            state.Snapshot,
				Variables:           state.Variables,
				VariableEnvironment: state.VariableEnvironment,
				RunID:               runID,
			}, nil
		},
	); err != nil {
		return fmt.Errorf("error registering get snapshot handler: %w", err)
	}

	return nil
}

func stackWorkflowApplyUpdateHandler(ctx workflow.Context, state *stackState, input *ApplyInput) (result *ApplyResult, retErr error) {
	logger := workflow.GetLogger(ctx)

	workflowID := workflow.GetInfo(ctx).WorkflowExecution.ID
	operationID := workflow.GetCurrentUpdateInfo(ctx).ID

	if err := stackWorkflowApplyUpdateValidator(ctx, state, input); err != nil {
		return nil, err
	}

	logger.Info("Apply accepted",
		"planId", input.PlanID,
		"operationId", operationID,
		"revisionId", state.RevisionID,
		"destroy", input.Destroy,
		"automaticDrift", input.DriftPolicyID != "",
	)
	state.ApplyInProgress = true
	state.StateChangedDuringApply = false

	applySucceeded := false
	defer func() {
		if finishErr := finishStackWorkflowApply(ctx, state, applySucceeded); retErr == nil {
			retErr = finishErr
		} else if finishErr != nil {
			retErr = fmt.Errorf("apply finalisation also failed (%v): %w", finishErr, retErr)
		}
	}()

	syncStackWorkflowSearchAttributes(ctx, state)

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: input.GetTimeout(),
		RetryPolicy:         input.RetryPolicy(),
		HeartbeatTimeout:    input.GetHeartbeatTimeout(),
		WaitForCancellation: true,
	})

	cloneInput, savedPlan, err := resolveStackWorkflowApplySource(ctx, state, input)
	if err != nil {
		return nil, err
	}

	logger.Info("Running clone activity")
	var cloneResult *activities.CloneResult
	if err := workflow.ExecuteActivity(ctx, a.Clone, cloneInput).Get(ctx, &cloneResult); err != nil {
		logger.Error("Error executing clone activity", "error", err)
		return nil, err
	}

	defer pruneCloneDirectory(ctx, cloneResult.Dir)

	snapshot, err := prepareStackWorkflowApply(
		ctx, savedPlan, cloneResult.Dir, state.Variables, state.VariableEnvironment,
	)
	if err != nil {
		return nil, err
	}

	logger.Info("Running apply activity")
	applyInput := activities.ApplyInput{
		Destroy:             input.Destroy && savedPlan == nil,
		Dir:                 cloneResult.Dir,
		Import:              input.Import,
		LockTimeout:         input.LockTimeout,
		Move:                input.Move,
		OperationID:         operationID,
		Push:                input.Push,
		RemoveAddresses:     input.RemoveAddresses,
		ReplaceProvider:     input.ReplaceProvider,
		Untaint:             input.Untaint,
		WorkflowID:          workflowID,
		VariableEnvironment: state.VariableEnvironment,
		Variables:           state.Variables,
	}

	if savedPlan != nil {
		applyInput.Plan = savedPlan.Plan
		applyInput.Variables = savedPlan.Variables
		applyInput.VariableEnvironment = savedPlan.VariableEnvironment
	}

	events, savedPlan, err := executeStackWorkflowApply(ctx, state, input, savedPlan, &applyInput)
	if err != nil {
		logger.Error("Error executing apply activity", "error", err)
		return nil, err
	}

	logger.Info("Apply completed; recording configuration snapshot", "planId", input.PlanID, "eventCount", len(events))
	if savedPlan != nil {
		snapshot = savedPlan.Snapshot
		state.Variables = savedPlan.Variables
		state.VariableEnvironment = savedPlan.VariableEnvironment
	}

	state.Snapshot = snapshot // Store the snapshot for drift detection
	applySucceeded = true
	state.ContinueAsNewRequested = true
	return &ApplyResult{
		Events:      events,
		RefreshOnly: savedPlan != nil && savedPlan.RefreshOnly,
	}, nil
}

func resolveStackWorkflowApplySource(
	ctx workflow.Context,
	state *stackState,
	input *ApplyInput,
) (activities.CloneInput, *activities.GetPlanResult, error) {
	var savedPlan *activities.GetPlanResult

	cloneInput := activities.CloneInput{
		Snapshot: input.Snapshot,
	}

	if input.RemoveAddresses != nil || input.Move != nil ||
		input.Push != nil || input.ReplaceProvider != nil || input.Untaint != nil {
		cloneInput = activities.CloneInput{
			Snapshot: state.Snapshot,
		}
	}

	if input.PlanID != "" {
		var err error
		if input.RefreshStalePlan {
			savedPlan, err = refreshStackWorkflowApplyPlan(ctx, state, input)
		} else {
			savedPlan, err = getStackWorkflowApplyPlan(ctx, state, input.PlanID, input.Destroy)
		}
		if err != nil {
			return activities.CloneInput{}, nil, err
		}

		cloneInput = activities.CloneInput{
			Snapshot: savedPlan.Snapshot,
		}
	}

	return cloneInput, savedPlan, nil
}

func stackWorkflowGetLockIDQueryHandler(state *stackState) (string, error) {
	if state.LockInfo == nil {
		return "", nil
	}

	return state.LockInfo.ID, nil
}

func getStackWorkflowApplyPlan(ctx workflow.Context, state *stackState, planID string, destroy bool) (*activities.GetPlanResult, error) {
	logger := workflow.GetLogger(ctx)
	logger.Info("Querying existing plan", "planId", planID)

	var savedPlan *activities.GetPlanResult
	if err := workflow.ExecuteActivity(ctx, a.GetPlan, activities.GetPlanInput{PlanID: planID}).Get(ctx, &savedPlan); err != nil {
		return nil, fmt.Errorf("error getting saved plan: %w", err)
	}

	if savedPlan.WorkflowID != workflow.GetInfo(ctx).WorkflowExecution.ID {
		logger.Warn("Rejecting plan from another workspace", "planId", planID, "owningWorkflowId", savedPlan.WorkflowID)
		return nil, fmt.Errorf("plan belongs to another workspace")
	}
	if savedPlan.RevisionID == nil || state.RevisionID == nil || savedPlan.RevisionID.Compare(*state.RevisionID) != 0 {
		logger.Warn(
			"Rejecting stale saved plan",
			"planId", planID,
			"planRevisionId", savedPlan.RevisionID,
			"revisionId", state.RevisionID,
		)
		return nil, temporal.NewNonRetryableApplicationError(
			"Plan is stale. Generate a new plan.",
			tofee.TypePlanUnavailable,
			nil,
		)
	}
	if len(savedPlan.Snapshot) == 0 {
		return nil, temporal.NewNonRetryableApplicationError(
			"Plan configuration snapshot is missing. Generate a new plan.",
			tofee.TypeInvalidPlan,
			nil,
		)
	}

	if destroy && !savedPlan.Destroy {
		logger.Warn(
			"Rejecting ordinary apply plan for destroy",
			"planId", planID,
		)

		return nil, temporal.NewNonRetryableApplicationError(
			"Cannot destroy using an ordinary apply plan. Generate a destroy plan first.",
			tofee.TypeInvalidPlan,
			nil,
		)
	}

	return savedPlan, nil
}

func prepareStackWorkflowApply(
	ctx workflow.Context,
	savedPlan *activities.GetPlanResult,
	dir string,
	variables tofu.VariableInputs,
	environment map[string]string,
) ([]byte, error) {
	logger := workflow.GetLogger(ctx)

	if savedPlan != nil {
		variables = savedPlan.Variables
		environment = savedPlan.VariableEnvironment
	}

	logger.Info("Running init activity")
	if err := workflow.ExecuteActivity(ctx, a.Init, activities.InitInput{
		Dir:                 dir,
		OperationID:         workflow.GetCurrentUpdateInfo(ctx).ID,
		Variables:           variables,
		VariableEnvironment: environment,
		WorkflowID:          workflow.GetInfo(ctx).WorkflowExecution.ID,
	}).Get(ctx, nil); err != nil {
		logger.Error("Error executing init activity", "error", err)
		return nil, err
	}

	if savedPlan != nil {
		return savedPlan.Snapshot, nil
	}

	logger.Info("Running snapshot activity")

	var snapshot []byte
	if err := workflow.ExecuteActivity(
		ctx,
		a.Snapshot,
		activities.SnapshotInput{Dir: dir},
	).Get(ctx, &snapshot); err != nil {
		logger.Error("Error executing snapshot activity", "error", err)
		return nil, fmt.Errorf("error snapshotting configuration: %w", err)
	}

	return snapshot, nil
}

func finishStackWorkflowApply(ctx workflow.Context, state *stackState, succeeded bool) error {
	logger := workflow.GetLogger(ctx)

	// Keep mutations blocked until revision processing and invalidation finish.
	defer func() {
		state.ApplyInProgress = false

		syncStackWorkflowSearchAttributes(ctx, state)

		logger.Info(
			"Apply finalised",
			"succeeded", succeeded,
			"revisionId", state.RevisionID,
		)
	}()

	var err error
	if !succeeded && state.StateChangedDuringApply {
		logger.Warn("Failed apply changed state; rotating revision and invalidating saved plans")
	}
	if succeeded || state.StateChangedDuringApply {
		var revisionID *uuid.UUID
		revisionID, err = utils.UUID(ctx)
		if err == nil {
			state.RevisionID = revisionID
			state.StateChangedDuringApply = false
			logger.Info("Workspace revision updated", "revisionId", state.RevisionID)

			err = invalidateStackWorkflowPlans(ctx, state)
		}
	}

	if err != nil {
		state.ContinueAsNewRequested = false
	}

	return err
}

func invalidateStackWorkflowPlan(ctx workflow.Context, state *stackState, planID string) error {
	workflow.GetLogger(ctx).Info("Invalidating saved plan", "planId", planID)
	if err := workflow.SignalExternalWorkflow(
		ctx, planID, "", PlanWorkflowInvalidateSignal, nil,
	).Get(ctx, nil); err != nil {
		if _, ok := errors.AsType[*temporal.UnknownExternalWorkflowExecutionError](err); !ok {
			return fmt.Errorf("invalidate plan %q: %w", planID, err)
		}
	}

	state.PlanWorkflowIDs = slices.DeleteFunc(state.PlanWorkflowIDs, func(id string) bool {
		return id == planID
	})

	return nil
}

func invalidateStackWorkflowPlans(ctx workflow.Context, state *stackState) error {
	for len(state.PlanWorkflowIDs) > 0 {
		if err := invalidateStackWorkflowPlan(ctx, state, state.PlanWorkflowIDs[0]); err != nil {
			return err
		}
	}

	return nil
}

func executeStackWorkflowApply(
	ctx workflow.Context,
	state *stackState,
	input *ApplyInput,
	savedPlan *activities.GetPlanResult,
	applyInput *activities.ApplyInput,
) (tofu.UIEvents, *activities.GetPlanResult, error) {
	var events tofu.UIEvents
	err := workflow.ExecuteActivity(ctx, a.Apply, applyInput).Get(ctx, &events)
	applicationErr, ok := errors.AsType[*temporal.ApplicationError](err)
	if !ok || applicationErr.Type() != tofee.TypePlanVersionMismatch ||
		savedPlan == nil || state.StateChangedDuringApply {
		return events, savedPlan, err
	}

	replacement, err := replanStackWorkflowApply(ctx, state, input, savedPlan)
	if err != nil {
		return nil, savedPlan, err
	}

	applyInput.Plan = replacement.Plan
	applyInput.Variables = replacement.Variables
	applyInput.VariableEnvironment = replacement.VariableEnvironment

	events = nil
	err = workflow.ExecuteActivity(ctx, a.Apply, applyInput).Get(ctx, &events)
	return events, replacement, err
}

func replanStackWorkflowApply(
	ctx workflow.Context,
	state *stackState,
	input *ApplyInput,
	savedPlan *activities.GetPlanResult,
) (*activities.GetPlanResult, error) {
	return replaceStackWorkflowApplyPlan(ctx, state, input, savedPlan, savedPlan.Snapshot, tofu.PlansEquivalent)
}

func refreshStackWorkflowApplyPlan(
	ctx workflow.Context,
	state *stackState,
	input *ApplyInput,
) (*activities.GetPlanResult, error) {
	var reference *activities.GetPlanResult
	if err := workflow.ExecuteActivity(ctx, a.GetPlan, activities.GetPlanInput{
		PlanID: input.PlanID, ForReplan: true,
	}).Get(ctx, &reference); err != nil {
		return nil, fmt.Errorf("get approved plan reference: %w", err)
	}

	if reference.WorkflowID != workflow.GetInfo(ctx).WorkflowExecution.ID {
		return nil, temporal.NewNonRetryableApplicationError(
			"Plan belongs to another workspace.", tofee.TypeInvalidPlan, nil,
		)
	}
	if reference.Destroy || reference.RefreshOnly {
		return nil, temporal.NewNonRetryableApplicationError(
			"Refreshing stale destroy and refresh-only plans is not supported. Generate and review a new plan.",
			tofee.TypeInvalidPlan, nil,
		)
	}

	workflow.GetLogger(ctx).Info("Refreshing approved plan from current checkout",
		"originalPlanId", input.PlanID,
		"originalRevisionId", reference.RevisionID,
		"currentRevisionId", state.RevisionID,
	)

	return replaceStackWorkflowApplyPlan(ctx, state, input, reference, input.Snapshot, tofu.PlanChangesEquivalent)
}

func replaceStackWorkflowApplyPlan(
	ctx workflow.Context,
	state *stackState,
	input *ApplyInput,
	savedPlan *activities.GetPlanResult,
	snapshot []byte,
	compare func(json.RawMessage, json.RawMessage) (bool, error),
) (*activities.GetPlanResult, error) {
	logger := workflow.GetLogger(ctx)
	logger.Warn(
		"Creating replacement plan",
		"planId", input.PlanID,
	)

	child, err := startPlanWorkflow(ctx, &PlanState{
		WorkflowID:             savedPlan.WorkflowID,
		RevisionID:             state.RevisionID,
		Snapshot:               snapshot,
		Destroy:                savedPlan.Destroy,
		RefreshOnly:            savedPlan.RefreshOnly,
		Replace:                savedPlan.Replace,
		Variables:              savedPlan.Variables,
		VariableEnvironment:    savedPlan.VariableEnvironment,
		UseRecordedEnvironment: true,
		OperationID:            workflow.GetCurrentUpdateInfo(ctx).ID,
		CommonTimeout:          input.CommonTimeout,
		RetryPolicy:            input.RetryPolicy(),
	})
	if err != nil {
		return nil, err
	}

	var execution workflow.Execution
	if err := child.GetChildWorkflowExecution().Get(ctx, &execution); err != nil {
		return nil, fmt.Errorf("start replacement plan: %w", err)
	}

	state.PlanWorkflowIDs = append(state.PlanWorkflowIDs, execution.ID)

	ready, err := waitForStackWorkflowPlan(ctx, state, execution.ID, child)
	if err != nil {
		return nil, err
	}

	if !ready.HasChanges {
		return nil, temporal.NewNonRetryableApplicationError(
			"Replacement plan has no changes. Nothing was applied; review the workspace before proceeding.",
			tofee.TypeApplyFailed,
			nil,
		)
	}

	equivalent, err := compare(savedPlan.Details, ready.Details)
	if err != nil || !equivalent {
		logger.Warn(
			"Replacement plan requires fresh approval",
			"originalPlanId", input.PlanID,
			"replacementPlanId", execution.ID,
			"comparisonError", err,
		)

		return nil, temporal.NewNonRetryableApplicationError(
			fmt.Sprintf(
				"Replacement plan could not be confirmed equivalent. Nothing was applied. Review plan %s before applying it.",
				execution.ID,
			),
			tofee.TypeApplyFailed,
			err,
			tofee.OperationFailureDetails{Events: ready.Events},
		)
	}

	logger.Info(
		"Replacement plan matches approved changes",
		"originalPlanId", input.PlanID,
		"replacementPlanId", execution.ID,
	)

	return getStackWorkflowApplyPlan(ctx, state, execution.ID, input.Destroy)
}

func stackWorkflowApplyUpdateValidator(ctx workflow.Context, state *stackState, input *ApplyInput) error {
	if input == nil {
		return fmt.Errorf("requires ApplyInput data")
	}

	if err := input.Validate(); err != nil {
		return err
	}

	if (input.RemoveAddresses != nil || input.Move != nil ||
		input.Push != nil || input.ReplaceProvider != nil || input.Untaint != nil) &&
		len(state.Snapshot) == 0 {
		return fmt.Errorf("workspace has no configuration snapshot for state mutation")
	}

	if input.DriftPolicyID != "" {
		policy := state.DriftPolicy
		if state.DriftPolicyUpdating ||
			policy == nil ||
			policy.PolicyID != input.DriftPolicyID ||
			policy.Mode != string(DriftModeApply) {
			return fmt.Errorf("automatic drift apply rejected: policy is disabled, changed or being updated")
		}
	}

	return checkChangeCanBeMade(ctx, state)
}

func stackWorkflowDeleteUpdateHandler(ctx workflow.Context, state *stackState, input *DeleteInput) error {
	if err := checkStackWorkflowCanBeDeleted(ctx, state, input); err != nil {
		return err
	}

	workflow.GetLogger(ctx).Info(
		"Workspace deletion accepted; retaining infrastructure",
		"force", input.Force,
		"planCount", len(state.PlanWorkflowIDs),
	)
	state.DeleteRequested = true
	syncStackWorkflowSearchAttributes(ctx, state)

	if err := invalidateStackWorkflowPlans(ctx, state); err != nil {
		state.DeleteRequested = false
		syncStackWorkflowSearchAttributes(ctx, state)

		return fmt.Errorf("invalidate workspace plans before deletion: %w", err)
	}

	if err := updateStackDriftSchedule(ctx, nil); err != nil {
		state.DeleteRequested = false
		syncStackWorkflowSearchAttributes(ctx, state)

		return fmt.Errorf("remove drift schedule before workspace deletion: %w", err)
	}

	state.DriftPolicy = nil

	return nil
}

func stackWorkflowPlanUpdateHandler(ctx workflow.Context, state *stackState, input *PlanInput) (*PlanResult, error) {
	logger := workflow.GetLogger(ctx)

	if err := checkChangeCanBeMade(ctx, state); err != nil {
		return nil, err
	}

	if input.Destroy && len(state.State) == 0 {
		logger.Info("Nothing to destroy: workspace has no recorded state")
		return &PlanResult{HasChanges: false}, nil
	}

	revisionID := state.RevisionID

	planState := &PlanState{
		WorkflowID:          workflow.GetInfo(ctx).WorkflowExecution.ID,
		RevisionID:          revisionID,
		Destroy:             input.Destroy,
		RefreshOnly:         input.RefreshOnly,
		OperationID:         workflow.GetCurrentUpdateInfo(ctx).ID,
		Replace:             input.Replace,
		RetryPolicy:         input.RetryPolicy(),
		Snapshot:            input.Snapshot,
		Variables:           input.Variables,
		VariableEnvironment: input.VariableEnvironment,
		CommonTimeout:       input.CommonTimeout,
	}

	if input.Destroy || input.RefreshOnly {
		if len(state.Snapshot) == 0 {
			return nil, temporal.NewNonRetryableApplicationError(
				"Workspace has no successfully applied configuration snapshot",
				tofee.TypeSnapshotUnavailable,
				nil,
			)
		}

		planState.Snapshot = state.Snapshot
		planState.Variables = append(
			slices.Clone(state.Variables),
			input.Variables...,
		)
		if state.VariableEnvironment != nil {
			planState.VariableEnvironment = maps.Clone(state.VariableEnvironment)
			maps.Copy(planState.VariableEnvironment, input.VariableEnvironment)
			planState.UseRecordedEnvironment = true
		}

		logger.Info(
			"Creating plan from workspace snapshot",
			"revisionId", revisionID,
			"destroy", input.Destroy,
			"refreshOnly", input.RefreshOnly,
		)
	}

	child, err := startPlanWorkflow(ctx, planState)
	if err != nil {
		return nil, err
	}

	var execution workflow.Execution
	if err := child.GetChildWorkflowExecution().Get(ctx, &execution); err != nil {
		return nil, fmt.Errorf("error starting plan workflow: %w", err)
	}

	workflow.GetLogger(ctx).Info("Plan child started", "planId", execution.ID, "revisionId", revisionID, "destroy", input.Destroy)
	state.PlanWorkflowIDs = append(state.PlanWorkflowIDs, execution.ID)

	if state.DeleteRequested {
		if err := invalidateStackWorkflowPlan(ctx, state, execution.ID); err != nil {
			return nil, fmt.Errorf("invalidate plan during workspace deletion: %w", err)
		}

		return nil, ErrDeleteInProgress
	}

	if state.RevisionID == nil || revisionID == nil ||
		revisionID.Compare(*state.RevisionID) != 0 {
		err := invalidateStackWorkflowPlan(ctx, state, execution.ID)
		return nil, errors.Join(fmt.Errorf("plan is stale"), err)
	}

	return waitForStackWorkflowPlan(ctx, state, execution.ID, child)
}

func stackWorkflowPlanUpdateValidator(ctx workflow.Context, state *stackState, input *PlanInput) error {
	if input == nil {
		return fmt.Errorf("requires PlanInput data")
	}

	if err := input.Validate(); err != nil {
		return err
	}

	return checkChangeCanBeMade(ctx, state)
}

func stackWorkflowDeleteStateUpdateHandler(ctx workflow.Context, state *stackState) (bool, error) {
	logger := workflow.GetLogger(ctx)

	if state.LockInfo != nil {
		return false, nil
	}

	logger.Info("Deleting TF State")
	state.State = nil

	syncStackWorkflowSearchAttributes(ctx, state)

	return true, nil
}

func stackWorkflowLockStateUpdateHandler(ctx workflow.Context, state *stackState, lock *LockRequest) (*LockResult, error) {
	logger := workflow.GetLogger(ctx)

	if state.LockInfo != nil {
		if state.LockInfo.ID == lock.ID {
			return &LockResult{Acquired: true}, nil
		}

		logger.Warn("State lock acquisition rejected: another lock is held", "lockId", lock.ID, "existingLockId", state.LockInfo.ID)
		return &LockResult{
			Acquired:     false,
			ExistingLock: state.LockInfo,
		}, nil
	}

	logger.Info("Locking TF state", "lockId", lock.ID)
	state.LockInfo = lock

	return &LockResult{Acquired: true}, nil
}

func stackWorkflowPlanReadySignalHandler(ctx workflow.Context, state *stackState, notification *PlanReady) {
	logger := workflow.GetLogger(ctx)

	if notification.WorkflowID == "" || notification.RevisionID == nil {
		logger.Warn("Ignoring invalid plan readiness notification")
		return
	}

	if state.RevisionID == nil || notification.RevisionID.Compare(*state.RevisionID) != 0 {
		logger.Info(
			"Ignoring readiness notification for stale plan",
			"planWorkflowId", notification.WorkflowID,
			"revisionId", notification.RevisionID,
		)
		return
	}

	logger.Info(
		"Plan ready",
		"planWorkflowId", notification.WorkflowID,
		"revisionId", notification.RevisionID,
	)
}

func stackWorkflowReadStateQueryHandler(state *stackState) ([]byte, error) {
	return state.State, nil
}

func stackWorkflowUnlockStateUpdateHandler(ctx workflow.Context, state *stackState, lock *LockRequest) (*UnlockResult, error) {
	logger := workflow.GetLogger(ctx)

	if state.LockInfo == nil {
		return &UnlockResult{Released: true}, nil
	}

	if state.LockInfo.ID != lock.ID {
		logger.Warn("State unlock rejected: lock ID does not match", "lockId", lock.ID, "existingLockId", state.LockInfo.ID)
		return &UnlockResult{Released: false}, nil
	}

	logger.Info("Unlocking TF state", "lockId", lock.ID)
	state.LockInfo = nil

	return &UnlockResult{Released: true}, nil
}

func stackWorkflowWriteStateUpdateHandler(ctx workflow.Context, state *stackState, newState []byte, lockID string) (bool, error) {
	logger := workflow.GetLogger(ctx)

	if state.LockInfo == nil {
		if lockID != "" {
			logger.Warn("State write rejected: supplied lock is no longer held", "lockId", lockID)
			return false, nil
		}
	} else if state.LockInfo.ID != lockID {
		logger.Warn("State write rejected: lock ID does not match", "lockId", lockID)
		return false, nil
	}

	if !bytes.Equal(state.State, newState) {
		logger.Info("Updating TF State")
		state.State = newState

		if state.ApplyInProgress {
			state.StateChangedDuringApply = true
		}

		syncStackWorkflowSearchAttributes(ctx, state)
	}

	return true, nil
}

func syncStackWorkflowSearchAttributes(ctx workflow.Context, state *stackState) {
	logger := workflow.GetLogger(ctx)

	logger.Debug("Update stack workflow search attributes")

	hasResources, err := tofu.HasManagedResources(state.State)
	if err != nil {
		logger.Warn("Error checking workspace resources for search attributes", "error", err)
		return
	}

	phase := tofee.PhaseIdle
	if state.ApplyInProgress {
		phase = tofee.PhaseApplying
	}
	if state.DeleteRequested {
		phase = tofee.PhaseDeleting
	}

	if err := tofee.UpdateWorkspaceSearchAttributes(ctx, state.RevisionID, hasResources, phase); err != nil {
		logger.Warn("Error updating workspace search attributes", "error", err)
	}
}

func trimStackWorkflowStream(ctx workflow.Context, stream *workflowstreams.WorkflowStream) {
	logger := workflow.GetLogger(ctx)

	snapshot, err := stream.GetState(streamTTL)
	if err != nil {
		logger.Warn("Error reading progress stream", "error", err)
		return
	}

	excess := len(snapshot.Log) - retainedProgressEvents
	if excess <= 0 {
		return
	}

	if err := stream.Truncate(snapshot.BaseOffset + int64(excess)); err != nil {
		logger.Warn("Error trimming progress stream", "error", err)
	}
}

func waitForStackWorkflowPlan(
	ctx workflow.Context,
	state *stackState,
	planID string,
	child workflow.ChildWorkflowFuture,
) (*PlanResult, error) {
	var notification PlanReady
	var waitErr error

	readyChannel := workflow.GetSignalChannel(ctx, planReadySignalName(planID))
	selector := workflow.NewSelector(ctx)

	selector.AddReceive(readyChannel, func(channel workflow.ReceiveChannel, _ bool) {
		channel.Receive(ctx, &notification)
	})

	selector.AddFuture(child, func(future workflow.Future) {
		if err := future.Get(ctx, nil); err != nil {
			waitErr = fmt.Errorf("plan %q failed: %w", planID, err)
			return
		}

		waitErr = fmt.Errorf("plan %q completed before becoming ready", planID)
	})

	selector.AddReceive(ctx.Done(), func(_ workflow.ReceiveChannel, _ bool) {
		waitErr = ctx.Err()
	})

	selector.Select(ctx)

	if waitErr != nil {
		return nil, waitErr
	}

	if notification.WorkflowID != planID || notification.RevisionID == nil {
		return nil, fmt.Errorf("invalid readiness notification for plan %q", planID)
	}

	if state.RevisionID == nil ||
		notification.RevisionID.Compare(*state.RevisionID) != 0 {
		return nil, fmt.Errorf("plan is stale")
	}

	stackWorkflowPlanReadySignalHandler(ctx, state, &notification)

	if !notification.HasChanges {
		if err := invalidateStackWorkflowPlan(ctx, state, planID); err != nil {
			return nil, fmt.Errorf("close unchanged plan %q: %w", planID, err)
		}

		// Wait until the child has completed normally.
		if err := child.Get(ctx, nil); err != nil {
			return nil, fmt.Errorf("wait for unchanged plan %q to close: %w", planID, err)
		}
	}

	return &PlanResult{
		WorkflowID: planID,
		Events:     notification.Events,
		Details:    notification.Details,
		HasChanges: notification.HasChanges,
	}, nil
}
