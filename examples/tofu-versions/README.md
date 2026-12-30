# OpenTofu version upgrades

Creates a saved plan with OpenTofu 1.13.13, then applies it using a worker running
1.13.14. Tofee detects the mismatch, creates a replacement plan from the saved
snapshot and inputs, and applies it within the original Update only if equivalent.
Other differences require fresh approval.

Requires Docker Compose, Go and jq. Stop any other Tofee workers using the same
Temporal task queue. Run the following from this directory:

```sh
docker compose -f ../../dev/compose.yaml up -d --wait
set -a
. ./s3.env
set +a

docker compose up -d --build worker-v1
go run ../.. workspace new tofu-versions
plan_id=$(go run ../.. plan -o json | jq -er '.planId // empty')

docker compose stop worker-v1
docker compose up -d --build worker-v2
go run ../.. apply "$plan_id"
```

Run only one worker version at a time. Always use `--build` after changing Tofee:
restarting a container alone does not update its binary. The workers share the
`tofee-dev` network created by the dependency stack and use Floci at `floci:4566`.
Temporal worker versioning is disabled to isolate OpenTofu compatibility.

Follow recovery in `docker compose logs -f worker-v2`. Expect a non-retryable
`PlanVersionMismatch` Activity failure followed by replacement planning and apply.

Clean up before stopping the worker:

```sh
go run ../.. destroy --delete-workspace
docker compose down
```

The workspace must be absent before repeating `workspace new`. Shared dependencies
remain running; stop them separately with
`docker compose -f ../../dev/compose.yaml down` if no longer needed.
