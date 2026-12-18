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

package tofu

const (
	OutputTable UIOutput = "table"
	OutputJSON  UIOutput = "json"
	OutputYAML  UIOutput = "yaml"
)

const (
	OperationInit    = "init"
	OperationPlan    = "plan"
	OperationApply   = "apply"
	OperationDestroy = "destroy"
	OperationImport  = "import"
	OperationUntaint = "untaint"

	OperationStateReplaceProvider = "state replace-provider"
	OperationStateMove            = "state mv"
	OperationStatePush            = "state push"
	OperationStateRemove          = "state rm"
)

// OpenTofu's JSON UI message names are defined in its internal/command/views/json
// package, which cannot be imported here. Keep these values aligned with it.
const (
	MessageResourceDrift = "resource_drift"
	MessageDiagnostic    = "diagnostic"
	MessagePlannedChange = "planned_change"
	MessageChangeSummary = "change_summary"
	MessageOutputs       = "outputs"
	MessageApplyComplete = "apply_complete"
	MessageApplyErrored  = "apply_errored"
)

// Diagnostic severities and change actions match OpenTofu's
// internal/command/jsonentities package.
const (
	DiagnosticSeverityUnknown = "unknown"
	DiagnosticSeverityError   = "error"
	DiagnosticSeverityWarning = "warning"
	DiagnosticMissingVariable = "No value for required variable"
)

const (
	ActionNoOp   = "noop"
	ActionCreate = "create"
	ActionUpdate = "update"
	ActionDelete = "delete"
	ActionRead   = "read"
	ActionForget = "forget"
)

const (
	ResourceModeManaged = "managed"
	ResourceModeData    = "data"
)

const (
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusComplete  = "complete"
)

const (
	PlanFile           = "plan"
	AppliedPlanFile    = "tofee.tfplan"
	DependencyLockFile = ".terraform.lock.hcl"
	DataDirectory      = ".terraform"
	StateDirectory     = "terraform.tfstate.d"
	StateFile          = "terraform.tfstate"
	StateLockFile      = ".terraform.tfstate.lock.info"
	ErroredStateFile   = "errored.tfstate"
)

const (
	CommandStateReplaceProvider = "replace-provider"
	CommandState                = "state"
	CommandStateMove            = "mv"
	CommandStatePush            = "push"
	CommandStateRemove          = "rm"
)

const (
	FlagAutoApprove = "-auto-approve"
	FlagChdir       = "-chdir"
	FlagJSON        = "-json"
)

// ExitCodeChanges is returned by plan -detailed-exitcode when changes are present.
const ExitCodeChanges = 2

// StateFormatVersion is the raw state format supported by HasManagedResources.
const StateFormatVersion = 4

var OutputTypes = []UIOutput{
	OutputTable,
	OutputJSON,
	OutputYAML,
}

const PushedStateFile = "tofee-push.tfstate"
