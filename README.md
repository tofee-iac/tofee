# Tofee

Durable infrastructure as code, powered by [Temporal](https://temporal.io) and
[OpenTofu](https://opentofu.org).

Tofee runs plans and applies on Temporal workers. It keeps configuration snapshots,
saved plans and infrastructure state together, so you can review a plan now and
apply it later without passing a plan file between machines. Scheduled drift checks
can report changes or apply a corrective plan.

OpenTofu still handles providers, dependencies and infrastructure changes. Tofee
provides durable orchestration around it, with a familiar CLI and no requirement
to adopt a particular Git hosting or pull request workflow.

Tofee is currently a proof of concept. Feedback and experimentation are welcome.

<!-- toc -->

* [Quick start](#quick-start)
* [How it works](#how-it-works)
* [CLI](#cli)
* [Plans and configuration](#plans-and-configuration)
* [Workspaces and state](#workspaces-and-state)
* [Scheduled drift detection](#scheduled-drift-detection)
* [Configuration and diagnostics](#configuration-and-diagnostics)
* [Kubernetes and development](#kubernetes-and-development)

<!-- Regenerate with "pre-commit run -a markdown-toc" -->

<!-- tocstop -->

## Quick start

Install [Docker Compose](https://docs.docker.com/compose/install/),
[OpenTofu](https://opentofu.org/docs/intro/install/), the
[Temporal CLI](https://docs.temporal.io/cli) and the Tofee CLI from
[Releases](https://github.com/tofee-iac/tofee/releases). From a checkout:

```sh
git clone https://github.com/tofee-iac/tofee.git
cd tofee
set -a
. ./dev/example.env
set +a
docker compose -f dev/compose.yaml up -d --wait
tofee worker
```

Compose runs the dependencies. The worker runs on your machine and uses OpenTofu
from your PATH. In a second terminal, from the repository root:

```sh
set -a
. ./dev/example.env
set +a
# Activate the published worker version after it starts polling.
temporal worker deployment set-current-version --deployment-name tofee \
  --build-id "$(tofee version | sed -n 's/^Git commit: //p')"
cd examples/basic
tofee apply
tofee output
```

The example creates an S3 bucket in Floci; review the plan and type `yes` to apply
it. Run `tofee plan` followed by `tofee apply plan:<id>` to save and apply a plan
separately. Source `dev/example.env` in each new CLI terminal. These credentials
are for local development.

Use `tofee destroy` to remove the example infrastructure. Stop the worker with
Ctrl+C. From the repository root, `docker compose -f dev/compose.yaml down` stops
the dependencies and keeps their data volumes.

## How it works

The CLI snapshots local configuration and sends it to Temporal. Workers restore
that snapshot, initialise OpenTofu and run its commands. They do not need access
to the client's source directory.

Each workspace has a stack workflow that owns its state and coordinates changes.
Each saved plan has its own workflow and records the configuration, variable inputs
and state revision it was planned against. Successful applies advance the revision
and close other plans based on the previous revision. A stale plan must be replanned.
Plans with no changes close automatically.

The CLI waits for results, but accepted work runs on the worker. Closing the CLI
is not a cancellation mechanism. A failed apply can leave infrastructure partially
changed; inspect its result and create a fresh plan before continuing.

Temporal stores the workflow history. External S3-compatible storage holds payloads
above the configured threshold, including large configuration and state snapshots.
External storage is required for both the CLI and workers. They need access to
the same bucket and compatible data-converter settings. Provider credentials
normally belong on the worker.

## CLI

See the [CLI command reference](docs/cli/tofee.md) for commands, flags and defaults.

## Plans and configuration

`plan` and a fresh `apply` read the current directory, or `--file-path`:

```sh
tofee plan --file-path ./infrastructure
tofee plan --var 'region=eu-west-2' --var-file ./staging.tfvars
tofee plan --replace aws_s3_bucket.example
tofee plan --refresh-only
tofee plan --destroy
```

Repeated `--var` and `--var-file` flags preserve their combined order. OpenTofu
loads automatic variable files from the snapshot. Client `TF_VAR_*` values override
worker values; the resolved environment is retained for saved plans and drift checks.
Missing required variables prompt in an interactive terminal. Use `--input=false`
to fail without prompting in automation.

Saved-plan applies use the plan's snapshot. `destroy`, `plan --destroy` and
`plan --refresh-only` use the workspace's stored snapshot rather than current files.
`destroy` also accepts a saved destroy-plan ID. Use `--auto-approve` to skip approval
when applying or destroying without a plan ID.

Snapshots retain the dependency lockfile. Add a `.tofeeignore` file to the source
root for Git-style exclusion patterns. Tofee always excludes its working directories,
Git metadata, state files and its generated plan file. Other files are included
unless excluded explicitly.

List plans with `tofee plan list`; add `--all` for failed and closed plans or
`--all-workspaces` to widen the scope. Export a plan for inspection:

```sh
tofee plan export plan:<id> --directory ./exported-plan
```

The new directory contains `tofee.tfplan`, `configuration/` and `metadata.json`,
including the recorded variable inputs. Exporting does not make a stale plan valid.

## Workspaces and state

```sh
tofee workspace new staging
tofee workspace list
tofee workspace select staging
tofee workspace show
```

`new` also selects the workspace. Plans and applies create the selected workspace
implicitly when needed. The default selection is `default`; the selection is
stored locally in `.tofee/workspace`. Change its directory with `--data-dir` or
`TF_DATA_DIR`, independently of `--file-path`.

Tofee workspaces isolate Temporal-managed state. The HTTP backend does not support
native OpenTofu workspaces, so use `var.workspace`, which Tofee supplies through
`TF_VAR_workspace`, rather than `terraform.workspace`.

`show` displays recorded resources and outputs. `output [name]` displays outputs.
State commands include `list`, `show`, `pull`, `push`, `rm`, `mv` and
`replace-provider`. `import <address> <id>` imports a resource and `untaint <address>`
clears a taint. State moves are restricted to the selected workspace.

`workspace delete <name>` closes a workspace without destroying infrastructure.
It rejects the selected workspace or one containing managed resources unless
`--force` is supplied. Prefer `destroy --delete-workspace` when removing both.

## Scheduled drift detection

Drift checks plan against the last successfully applied configuration snapshot.
Configure a separate schedule for each workspace:

```sh
tofee workspace drift configure --schedule '0 * * * *' \
  --mode notify --notify-target notify.noop
tofee workspace drift show
tofee workspace drift disable
```

Schedules use UTC; `--jitter` adds an optional random delay. In `notify` mode,
changes produce a saved plan and call the named notification Activities.
`notify.noop` writes to the worker log. Custom notification Activities can be
registered on the same Temporal namespace and task queue.

Use `--mode apply` to apply detected changes automatically. Disabling or changing
the policy prevents an earlier check from starting an apply under the old policy;
it does not undo an apply already started.

## Configuration and diagnostics

Use `tofee <command> --help` for the complete flag reference. Connection settings
include `TEMPORAL_ADDRESS`, `TEMPORAL_NAMESPACE`, `TEMPORAL_API_KEY` and
`TEMPORAL_TLS`. External storage settings use `EXTERNAL_STORAGE_S3_*`. Standard
AWS credential environment variables and the SDK's default credential chain
are also supported. The payload threshold defaults to 256 KB.

Workers prepare the required Temporal search attributes on startup. Cloud
preparation needs the appropriate Cloud API permissions. To manage attributes
separately, provision the following and use `worker --skip-search-attributes`:

* Bool: `TofeeHasChanges`, `TofeeHasResources`.
* Keyword: `TofeePhase`, `TofeePlanMode`, `TofeePlanWorkspace`, `TofeeRevisionID`.

Execution flags include `--timeout` (one hour per attempt), `--max-attempts` (five),
`--heartbeat-timeout` (one minute) and `--lock-timeout` (no waiting). Retry interval,
maximum interval and backoff are configurable too. Workers cache provider downloads
and use `--tmp-dir` for execution files. Workers sharing a task queue must share
those execution files; the Helm chart documents the storage options.

Plan, apply, show, output and several listing commands support `-o json` and
`-o yaml` alongside human-readable output. `--no-color` disables colour.
`output` and `show` hide sensitive values in human-readable output unless
`--show-sensitive` is supplied. JSON and YAML include sensitive values.

Worker logs go to the console. Other commands write rotating logs to:

| OS | Default log file |
| --- | --- |
| Linux | `~/.local/state/tofee/tofee.log`, or `$XDG_STATE_HOME/tofee/tofee.log` |
| macOS | `~/Library/Logs/tofee/tofee.log` |
| Windows | `%LOCALAPPDATA%\tofee\logs\tofee.log` |

Errors print the log file path. `--log-level debug` or `trace` adds detail and shows
live OpenTofu progress. For payload encryption, see `--convert-data`,
`--converter-key-path` and `--codec-endpoint` in `tofee --help`.

## Kubernetes and development

The [Helm chart](charts/tofee/README.md) deploys workers with optional RustFS payload
storage. Temporal is configured separately.

Published binaries and images enable pinned Temporal worker versioning using the
Git commit as the Build ID and `tofee` as the default deployment name. Without the
Temporal Worker Controller, activate each new version after it starts polling,
as in the quick start. The Build ID is printed in the worker startup log and by
`tofee version`. Use the Temporal CLI's address, namespace and authentication
options for your server. Keep older workers available while workflows are pinned
to them. See [Temporal's rollout guidance](https://docs.temporal.io/production-deployment/worker-deployments/worker-versioning/roll-out-and-pin).

To build the host CLI from source, use the Go toolchain in [go.mod](go.mod):

```sh
go build -o ./tmp/tofee .
export PATH="$PWD/tmp:$PATH"
```

This source build leaves the Build ID empty and disables worker versioning, so
skip the activation command when using it or `go run . worker`.

Compose stores dependency data in named volumes. Worker execution files are
temporary. The Temporal UI is at <http://localhost:8233>. Worker logs appear in
the terminal running `tofee worker`.

The [devcontainer](.devcontainer/devcontainer.json) includes development tools.
`make minikube` installs local cluster dependencies, including Temporal and Floci;
`skaffold dev` builds and reloads the worker. Use Compose or Minikube separately,
and access cluster services through your preferred port-forwarding tool. Stop
standalone development services before using Compose, as they share host ports.

Run `go test -race ./...` and `pre-commit run --all-files` before submitting changes.
The chart README is generated from `charts/tofee/README.tpl` and `values.yaml` by
`helm-docs` through pre-commit. Edit those sources rather than the generated file.
Use [Conventional Commits](https://www.conventionalcommits.org) for commit messages.
