# Basic lifecycle

Creates an S3 bucket in local Floci. Demonstrates planning, applying, outputs,
destruction and scheduled drift correction, with state and saved plans in Temporal.

Requires Docker Compose, Go and OpenTofu on your PATH. The helper scripts also use
Bash and jq. Run the following from this directory:

```sh
docker compose -f ../../dev/compose.yaml up -d --wait
set -a
. ./s3.env
set +a
go run ../.. worker
```

In a second terminal, enter this directory and repeat the environment setup above
before running:

```sh
go run ../.. apply
go run ../.. output
go run ../.. destroy --delete-workspace
```

Review the plan and type `yes` when prompted. Compose runs the dependencies; the
worker runs locally. Stop other workers using the same Temporal task queue first.

The scripts provide alternative flows:

- `bash plan.sh`: creates a saved plan and immediately applies it.
- `bash apply.sh`: plans and applies with automatic approval.
- `bash destroy.sh`: creates and applies a destroy plan, then deletes the workspace
  when there are changes.
- `bash drift.sh`: enables scheduled automatic drift correction. Apply first;
  manually delete the bucket in Floci to test recovery. Disable the schedule with
  `go run ../.. workspace drift disable`.

To use GCS payload storage, source `gcs.env` instead of `s3.env` in both terminals.
The example infrastructure remains an S3 bucket in Floci.

Stop the worker with Ctrl+C. From this directory,
`docker compose -f ../../dev/compose.yaml down` stops dependencies and retains data.
