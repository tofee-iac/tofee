# Refreshing stale plans

Uses two independent random IDs to demonstrate preserving approval when a plan
becomes stale. The resources need no cloud credentials; RustFS stores Temporal
payloads.

Requires Docker Compose, Go, OpenTofu and jq. Run from this directory:

```sh
docker compose -f ../../dev/compose.yaml up -d --wait
set -a
. ./s3.env
set +a
go run ../.. worker
```

In a second terminal, enter this directory, repeat the environment setup, then run:

```sh
bash run.sh
```

Stop other workers on the same Temporal task queue first. Rebuild or restart your
worker after changing Tofee so it includes `--refresh-stale-plan` support.

The script creates and selects workspace `stale-plans`, automatically applies the
initial configuration, and saves two replacement plans on the same revision. It
applies plan A, confirms that ordinary apply rejects plan B as stale, then applies
B with `--refresh-stale-plan`. It prints both plan IDs, shows the resulting state,
then automatically destroys both resources and deletes the workspace. Unexpected
errors stop the script before cleanup so you can inspect the failure.

The configuration stays unchanged. Only unrelated state changes and no-op entries
are ignored during comparison; different configuration or proposed changes still
require fresh approval. There are no outputs, so replacing the first ID does not
introduce output changes into the second plan.

After a successful run, the example is ready to run again. If a run fails, inspect
and clean up from this directory before rerunning:

```sh
go run ../.. show
go run ../.. destroy --delete-workspace
```

Keep the worker running until cleanup finishes, then stop it with Ctrl+C. Shared
dependencies remain running; stop them separately with
`docker compose -f ../../dev/compose.yaml down` when no longer needed.
