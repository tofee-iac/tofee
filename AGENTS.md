# Agent Instructions

## Project overview

Toforal is a Go proof of concept for durable infrastructure as code using
OpenTofu and Temporal.

Users provide an OpenTofu configuration source and workspace. A long-running
Temporal entity workflow manages planning, approval, application, destruction,
state, and outputs for that stack.

Keep the implementation small and understandable. Build working behaviour
incrementally; do not introduce abstractions or features for hypothetical needs.

## Authorization and scope

Treat questions, exploration, planning, preferences, and links as discussion,
not permission to implement.

Only create or modify files, write implementation code, change settings, or act
in external systems when explicitly asked. Read-only research is fine.

By default, provide requested code and file contents inline. Only write files
when explicitly asked to write them.

Agreement on an approach or technology does not authorize implementation.
Keep authorized work within the requested scope.

Do not provision, modify, or destroy infrastructure, publish releases, push
code, or send messages without authorization covering that action. Permission
to implement a feature does not automatically authorize executing it against
an infrastructure environment.

Do not delegate to subagents unless explicitly requested.

## Product boundaries

- Use Go and the Temporal Go SDK.
- Distribute Toforal as a standalone binary.
- Use the user's installed OpenTofu executable.
- Do not bundle OpenTofu or add a Docker image unless requested.
- Do not implement an OpenTofu version manager.
- Reuse OpenTofu's engine, providers, dependency graph, and state format.
- Do not fork or extract OpenTofu internals unless requested.
- Keep CLI invocation details inside the OpenTofu adapter.
- Managing desired infrastructure does not imply automatically upgrading
  providers/modules or automatically repairing drift.
- Do not expand into a hosted platform, UI, coding agent, or Zigflow extension
  without a request.

## CLI

The current execution command is `toforal run`. The `version` command reports
Toforal and OpenTofu version information.

There is no `toforal init` command. Initialization is an internal prerequisite
of operations that need it.

The intended `run` behaviour is to:

- Accept a configuration source and an OpenTofu workspace.
- Connect to Temporal and start a worker.
- Start or reconnect to the stack's entity workflow.
- Remain available to execute operations.

Starting `run` must not implicitly apply or destroy infrastructure.

Stopping the worker does not destroy infrastructure or erase workflow state.
Restarting should reconnect to the same entity rather than reset it.

Do not assume planned behaviour is already implemented. Read the current code
and distinguish scaffolding from working features.

## Identity and task routing

Keep these concepts distinct:

- Configuration source: where configuration is obtained.
- OpenTofu workspace: which instance of that configuration is managed.
- Stack identity: the stable identity of the managed entity.
- Task queue: routes work to workers capable of executing it.

Avoid accidental identity collisions between configurations using the same
workspace name.

Do not use random or process-specific identifiers for persistent stack identity.
Do not silently change an existing stack's identity when restarting.

Workers sharing a task queue must be interchangeable for the tasks they receive,
including access to configuration, recovery material, credentials, and compatible
execution tools. A shared queue does not provide filesystem affinity.

Keep naming and configuration minimal. Do not add required arguments or
configuration files without a concrete need.

## Stack entity workflow

Use `StackWorkflow` as the Go workflow function. Preserve existing registered
workflow names unless deliberately changing their compatibility contract.

One entity represents one independently managed configuration/workspace and its
OpenTofu state boundary.

The workflow owns:

- Accepted configuration revisions.
- The authoritative recorded OpenTofu state snapshot.
- Pending plans and approvals.
- Operation status and recorded outputs.
- Request deduplication information where necessary.

Do not split authoritative OpenTofu state into one workflow per resource.
OpenTofu remains responsible for resource dependency ordering and execution.

Child workflows are optional. Introduce them only for a concrete lifecycle need,
not merely to mirror the resource graph.

## Operations and queries

The intended interface includes:

| Operation | Purpose |
| --- | --- |
| `plan` | Produce a saved plan against an identified configuration and state revision. |
| `approve` | Approve a specific pending plan. |
| `apply` | Execute the identified, authorized plan. |
| `destroy` | Request infrastructure destruction through the same controlled lifecycle. |
| `state` | Query the latest recorded state. |
| `output` | Query recorded outputs. |
| `status` | Query operation and recovery status. |

Implement these incrementally rather than building the whole interface upfront.

Prefer Updates when callers need validation, a result, or an operation ID.
Use Signals for intentionally asynchronous requests.

Distinguish accepting a request from completing its operation.

Queries must be read-only, non-blocking, and free of external I/O. They report
recorded information, not a fresh observation of infrastructure.

Serialize operations explicitly. Handlers can interleave when waiting on
Activities. Reject busy requests or use a simple queue before introducing
concurrent stack operations.

Approval must identify a particular plan and its revisions. Do not use an
unqualified boolean approval flag. Superseded plans require new approval.

## Configuration snapshots

Read configuration through Activities, not Workflow filesystem access.

For the current worker-owned source model:

1. Resolve the source.
2. Capture relative paths and file contents.
3. Assign a revision/content identity.
4. Plan against an execution directory built from that snapshot.

For VCS sources, record the resolved commit rather than relying on a mutable
branch name.

Treat each snapshot as a complete replacement so deleted files cannot linger.

Include the lockfile and relevant variable inputs. Configuration may also depend
on `.tofu`, JSON configuration variants, local modules, templates, and other
supporting files.

For the PoC, support a clearly defined subset and reject unsupported dependencies
rather than silently producing an incomplete snapshot.

Do not reread a mutable source directory when applying an approved plan.
Preserve its matching configuration and execution artifacts.

## OpenTofu execution and versioning

Use Activities for subprocesses, filesystem access, source retrieval, and other
side effects. Keep Workflow code deterministic.

Resolve `tofu` from the worker's environment. An explicitly configured executable
path may be added when needed.

Report the selected executable and version. The client's installed OpenTofu is
irrelevant if a different machine executes the Activity.

Record the engine version associated with plans. Do not silently execute an
approved plan with a different engine version.

Preserve `.terraform.lock.hcl`. Normal execution must not implicitly use
`init -upgrade`.

The lockfile pins providers, not remote modules. Use exact module versions or
immutable source references where reproducibility is required.

## Initialization and execution directories

Successful initialization on one worker does not initialize another worker.

Prepare the directory and run initialization inside each execution Activity that
requires it, before planning or applying. Do not rely on a separate completed
initialization Activity's local files.

A typical operation:

1. Materialize its configuration and lockfile.
2. Restore the appropriate state without overwriting newer recovery material.
3. Initialize dependencies without interactive prompts or implicit upgrades.
4. Select the intended OpenTofu workspace.
5. Execute the requested command.
6. Capture diagnostics, artifacts, outputs, and updated state as appropriate.

Once dependency selections exist, prefer read-only lockfile initialization.
Treat dependency caches as an optimization, not durable state.

Account for workspace-specific local state paths. Do not assume every workspace
uses the default `terraform.tfstate` location.

Use isolated execution directories. Working-directory selection should be
explicit; avoid process-wide directory changes.

## State and recovery

The proposed architecture stores authoritative recorded state in Temporal rather
than a conventional OpenTofu remote backend.

Preserve the actual OpenTofu state snapshot, including lineage and serial.
Human-readable output and `show -json` are not substitutes for the state file.

Reject incompatible backend configuration rather than silently rewriting it.

An apply and Activity completion are not one transaction. Infrastructure and
local state can change before Temporal records the result.

- Return captured stdout/stderr alongside command errors.
- Capture usable updated state after partial failures.
- Do not assume failed apply means rollback.
- Do not blindly retry mutations using an old workflow snapshot.
- Establish how in-progress state survives worker failure before claiming
  recoverable execution.
- A persistent workspace is an acceptable PoC approach if its limitations are
  explicit.
- Prevent overlapping attempts, including subprocesses surviving timeouts.
- Heartbeats do not atomically persist OpenTofu state.
- Cancellation is not proof that every subprocess or provider operation stopped.
- Preserve recovery artifacts until their outcome is durably recorded.
- If the outcome is uncertain, enter a recovery-required state and block further
  mutations until resolved.

Do not claim exactly-once infrastructure changes or seamless worker failover
without implementing and verifying the necessary recovery mechanism.

## Continue-as-new

After a successful apply, continue as new from the main Workflow loop at a safe
boundary.

Finish handlers and in-flight work first. Carry forward accepted state, outputs,
revisions, pending requests, and required deduplication information.

Do not continue as new inside an Update handler or abandon pending messages.

Also handle history growth from plans, failures, and other requests. Successful
applies must not be the only possible rollover boundary.

The new run waits for work; it must not immediately apply again in a tight loop.

Continue-as-new bounds history growth, not individual payload size. Keep PoC
payloads small and surface clear limits. External storage is a separate design
decision, not a silent architectural change.

## Go conventions

- Prefer explicit, idiomatic Go and the standard library.
- Keep CLI wiring, Workflow orchestration, Activities, and process execution
  separate.
- Introduce interfaces at useful boundaries rather than everywhere.
- Pass subprocess arguments directly; do not construct shell command strings.
- Preserve error wrapping and useful diagnostics.
- Stream output through supplied writers while retaining captured output.
- Keep mutable buffers inside execution code when crossing serialization
  boundaries; use explicitly serializable results for Activities and Workflows.
- Do not automatically store verbose command logs in Workflow history.
- Treat state, plans, variables, and outputs as potentially sensitive.
- Do not log sensitive artifacts wholesale or confuse a `sensitive` marker with
  encryption.
- Avoid unrelated refactors, speculative configuration, and optional services.

## Examples and verification

Keep `examples/basic` a small, observable infrastructure lifecycle example.

The current example uses the AWS provider against local Floci. Use explicit
local endpoints and dummy credentials. Keep infrastructure resources separate
from Toforal's state ownership.

Use focused tests for meaningful behaviour, especially:

- Configuration snapshot replacement.
- Operation serialization and stale approvals.
- Initialization on a fresh worker directory.
- Partial failures and interrupted-apply recovery.
- State transfer and deduplication across continue-as-new.

Use Temporal's test facilities and controlled execution fixtures where suitable.
Real infrastructure execution requires authorization.

Format Go changes and run relevant checks. Do not add tests that merely mirror
the implementation or repeatedly run broad checks without a reason.

Explain what changed, what was verified, and remaining limitations. Keep
communication plain and concise. Challenge assumptions when useful, and do not
describe proposed behaviour as implemented.
