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
	"time"

	"github.com/tofee-iac/tofee/pkg/activities"
)

var a *activities.Activities

var (
	ErrApplyInProgress  = errors.New("an apply is already running")
	ErrDeleteInProgress = errors.New("workspace is closing")
)

const (
	WorkflowNameDrift = "DriftWorkflow"
	WorkflowNamePlan  = "PlanWorkflow"
	WorkflowNameStack = "StackWorkflow"
)

const (
	StackWorkflowApplyUpdate          = activities.ApplyStackPlanUpdate
	StackWorkflowConfigureDriftUpdate = "configureDrift"
	StackWorkflowDeleteUpdate         = "deleteUpdate"
	StackWorkflowDeleteStateUpdate    = "deleteState"
	StackWorkflowPlanUpdate           = "planUpdate"
	StackWorkflowWriteStateUpdate     = "writeState"
	StackWorkflowLockStateUpdate      = "lockUpdate"
	StackWorkflowUnlockStateUpdate    = "unlockUpdate"

	StackWorkflowReadDriftQuery     = "readDrift"
	StackWorkflowReadStateQuery     = "readState"
	StackWorkflowGetSnapshotQuery   = activities.GetSnapshotQuery
	StackWorkflowRegisterPlanUpdate = activities.RegisterStackPlanUpdate

	StackWorkflowPlanReadySignal = "planReady"
)

const (
	PlanWorkflowGetPlanQuery    = activities.GetPlanQuery
	StackWorkflowGetLockIDQuery = activities.GetLockIDQuery
)

const (
	TaskQueue = "tofee"
)

const (
	TypeWorkspaceDeleteBlocked = "WorkspaceDeleteBlocked"
	TypeEmptyInput             = "EmptyInput"
)

const retainedProgressEvents = 100

const streamTTL = 15 * time.Minute

const (
	DefaultActivityTimeout        = time.Hour
	DefaultHeartbeatTimeout       = time.Minute
	DefaultMaxAttempts      int32 = 5
	DefaultRetryInterval          = time.Second
	DefaultRetryMaxInterval       = time.Minute
	DefaultRetryBackoff           = 2.0
)

const (
	PlanModeApply       = "apply"
	PlanModeDestroy     = "destroy"
	PlanModeRefreshOnly = "refresh-only"
)
