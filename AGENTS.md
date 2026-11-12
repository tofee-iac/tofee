# Agent Instructions

## Project Overview

Toforal is the working name for a Go proof of concept that combines OpenTofu
configuration and execution with a durable Temporal entity workflow.

The goal is an idiomatic programming interface for managing infrastructure over
its lifetime. Users supply `.tf` configuration and interact through operations
and queries; they should not need to assemble CLI commands or parse terminal
output.

## Authorization and scope

Treat questions, exploration, planning, preferences, and links as discussion—not
permission to implement. Only create or modify files, write implementation code,
change settings, or act in external systems when explicitly asked. Read-only
research needed to answer questions is fine.

Agreeing to an approach, choosing a technology, or providing configuration does
not authorize implementation. If intent is ambiguous, answer the question and
ask before making changes. Keep authorized work within the requested scope.

Do not provision, change, or destroy real infrastructure, publish releases, push
code, or send messages without authorization covering that action. A request to
implement a feature does not itself authorize running it against a real account.

Do not delegate to subagents unless explicitly requested.

## Product boundaries

- This is a PoC. Prefer a small, understandable implementation over a platform.
- Use Go and the Temporal Go SDK.
- Bundling and invoking the OpenTofu binary is acceptable. Do not fork or extract
  its internal engine unless explicitly requested.
- Provide idiomatic, typed Go interfaces above the process boundary. Keep CLI
  details inside the execution adapter.
- Reuse OpenTofu's planning, dependency handling, providers, and state format.
  Do not recreate its resource execution engine.
- Initially, "up to date" means managing infrastructure against supplied desired
  configuration. Automatic provider/module upgrades and autonomous drift repair
  are separate scope decisions.
- Do not expand this into a coding agent, Zigflow extension, hosted SaaS, UI, or
  multi-tenant platform without a request.

## Entity workflow model

Use one long-lived entity workflow per independently managed stack/state boundary,
not one global workflow for every stack. Use a stable Workflow ID for the entity.

The workflow owns the latest accepted OpenTofu state snapshot, recorded outputs,
operation status, and the metadata needed to continue managing the stack.
Workflow state is reconstructed from history; worker memory is not durable storage.

Expose this initial conceptual interface:

| Operation | Purpose |
| --- | --- |
| `plan` | Produce a plan for a particular configuration and state revision. |
| `apply` | Apply an identified plan against its expected revision. |
| `destroy` | Explicitly request destruction through the same serialised execution path. |
| `state` | Read the latest recorded state snapshot. |
| `output` | Read recorded OpenTofu outputs. |
| `status` | Read operation progress and success, failure, or recovery status. |

Prefer Updates when callers need validation, a result, or an operation ID.
Signals are appropriate for intentionally asynchronous requests. Choose and
document whether an Update returns on acceptance or completion; never conflate
the two. Queries are read-only and must not execute OpenTofu or perform I/O.

Serialise stack operations explicitly. An entity workflow does not automatically
prevent handlers from interleaving while they await Activities. For the PoC,
reject busy requests or use a small explicit queue rather than introduce parallel
stack operations.

Queries report the latest recorded snapshot, not live cloud state. Expose whether
an operation is running or recovery is needed so an old snapshot is not presented
as current infrastructure truth.

## OpenTofu execution and state

Perform process execution, filesystem access, provider calls, and other side
effects inside Activities. Keep Workflow code deterministic and use Temporal's
workflow-safe concurrency, time, and cancellation primitives.

The initial intended flow is:

1. Materialise the configuration and accepted state into an isolated workspace.
2. Execute the bundled OpenTofu binary using local state.
3. Capture updated state, outputs, diagnostics, and the operation outcome.
4. Record the outcome in the workflow, including usable partial state on failure.

Do not silently configure a conventional OpenTofu remote backend. The proposed
design stores accepted state within Temporal. If supplied configuration declares
an incompatible backend, reject it clearly rather than silently rewriting it.

Preserve the actual OpenTofu state snapshot. Human-readable output or `show -json`
output is not a replacement for the state file. Preserve lineage and serial
metadata; do not synthesise resource identities.

Bind plans to their configuration revision, state revision, and execution
versions. Retain the actual saved plan if promising to apply that plan. Do not
silently re-plan and execute a different change. Reject stale or mismatched plans.

## Recovery is part of the design

An OpenTofu apply and a Temporal Activity completion are not one transaction.
Infrastructure can change and local state can advance before Temporal records
the result. Never claim that Temporal automatically makes an apply exactly once.

- Do not use disposable local state plus blind Activity retries for mutations.
- Capture updated state after ordinary failures as well as successes. An apply
  can partially succeed; failure does not imply rollback.
- Before enabling mutating retries, establish how in-progress state survives a
  worker/process failure. A persistent per-stack workspace is an acceptable PoC
  option, with its disk/recovery limitations documented.
- Do not overwrite newer recoverable workspace state with an older workflow
  snapshot when retrying.
- Prevent overlapping attempts, including an old process surviving an Activity
  timeout. Temporal-side serialisation alone does not fence that process.
- If the outcome cannot be established safely, record `recovery_required` and
  stop further mutations until explicitly resolved.
- Heartbeats and cancellation support are useful, but are not atomic state
  persistence or proof that a subprocess stopped.
- Retain recovery material until its result is durably recorded. Do not clean it
  up merely because the command exited.

Keep the persistence mechanism minimal, but do not hide the failure window. A PoC
may have documented limitations; it must not advertise guarantees it lacks.

## Continue-as-new

After a successful apply, continue as new from the main Workflow loop once
handlers and in-flight work have finished. Carry forward the accepted state,
outputs, revisions, pending requests, and necessary deduplication metadata.

Do not call continue-as-new inside an Update handler or abandon pending messages.
Maintain application-level request IDs across runs where needed; server Update
deduplication is scoped to a run.

Also consider history growth from plans, failures, and other messages. Successful
applies must not be the only possible rollover boundary. A new run waits for work;
it must not immediately apply again in a tight loop.

Continue-as-new bounds history growth, not the size of an individual state
snapshot. Keep PoC payloads small and fail clearly before exceeding service limits.
Externalising large artifacts or state is a future design decision, not a silent
change to the proposed architecture.

## Go and engineering conventions

- Write straightforward, idiomatic Go with explicit dependencies and clear errors.
- Keep Workflow orchestration separate from OpenTofu execution and workspace
  management. Introduce interfaces at useful testing boundaries, not everywhere.
- Prefer the standard library and established dependencies. Avoid speculative
  abstractions, generic frameworks, and configuration without a concrete need.
- Pass process arguments directly rather than constructing shell command strings.
- Pin the bundled engine version. Keep execution environments reproducible and
  avoid silently upgrading providers between plan and apply.
- Treat state, saved plans, configuration, outputs, and diagnostics as potentially
  sensitive. Do not log them wholesale or commit credentials/state artifacts.
  Do not mistake OpenTofu's `sensitive` marker for encryption in Temporal history.
- Keep changes focused. Do not perform unrelated refactors or introduce optional
  services, telemetry, or deployment infrastructure without a reason in scope.

## Verification and communication

Use focused tests for meaningful behaviour: operation serialisation, stale plans,
partial failure state, duplicate requests across runs, and continue-as-new state
transfer. Verify recovery behaviour before describing it as supported.

Use Temporal's test facilities for Workflow behaviour and controlled local
fixtures/fakes for engine interaction. Keep real-cloud integration tests opt-in
and separately authorised. Do not add tests that merely mirror implementation or
repeat broad checks after they already passed without a new reason.

Format Go changes and run relevant tests/checks. Report what changed, what was
verified, and remaining limitations. Distinguish a proposed design from behaviour
that has actually been implemented and exercised.

Communicate plainly and concisely. Explain tradeoffs and challenge assumptions
when useful. Ask only for decisions that materially affect the authorised work;
resolve routine implementation details within its scope.
