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

package tofee

const (
	ErrUnableToCreateClient = "Unable to create client"
)

const SnapshotIgnoreFileName = ".tofeeignore"

const (
	TypeUntaintFailed              = "UntaintFailed"
	TypeApplyFailed                = "ApplyFailed"
	TypeImportFailed               = "ImportFailed"
	TypeInitFailed                 = "InitFailed"
	TypeInvalidLockID              = "InvalidLockID"
	TypeInvalidPlanID              = "InvalidPlanID"
	TypeInvalidPlan                = "InvalidPlan"
	TypeOperationFailed            = "OperationFailed"
	TypePlanFailed                 = "PlanFailed"
	TypePlanNotFound               = "PlanNotFound"
	TypePlanNotReady               = "PlanNotReady"
	TypePlanUnavailable            = "PlanUnavailable"
	TypePlanVersionMismatch        = "PlanVersionMismatch"
	TypeRevisionIDNotSet           = "RevisionIDNotSet"
	TypeSnapshotUnavailable        = "SnapshotUnavailable"
	TypeStateReplaceProviderFailed = "StateReplaceProviderFailed"
	TypeStateMoveFailed            = "StateMoveFailed"
	TypeStatePushFailed            = "StatePushFailed"
	TypeStateRemoveFailed          = "StateRemoveFailed"
	TypeWorkspaceUnavailable       = "WorkspaceUnavailable"
)
