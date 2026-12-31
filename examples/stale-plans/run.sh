#!/usr/bin/env bash
# Copyright 2026 Tofee authors <https://github.com/tofee-iac/tofee/graphs/contributors>
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.


set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

tofee() {
  go run ../.. "$@"
}

echo "Creating the dedicated stale-plans workspace"
tofee workspace new stale-plans

echo "Creating both random IDs"
tofee apply --auto-approve

echo "Planning replacement of the first random ID"
plan_a=$(tofee plan --replace=random_id.first -o json)
plan_a_id=$(jq -er 'select(.hasChanges == true) | .planId | select(type == "string" and length > 0)' <<< "$plan_a")

echo "Planning replacement of the second random ID on the same revision"
plan_b=$(tofee plan --replace=random_id.second -o json)
plan_b_id=$(jq -er 'select(.hasChanges == true) | .planId | select(type == "string" and length > 0)' <<< "$plan_b")

printf '\nPlan A: %s\nPlan B: %s\n\n' "$plan_a_id" "$plan_b_id"

echo "Applying plan A, which makes plan B stale"
tofee apply "$plan_a_id"

echo "Checking that ordinary apply rejects plan B"
if stale_result=$(tofee apply "$plan_b_id" -o json); then
  echo "Expected plan B to be rejected as stale, but apply succeeded" >&2
  exit 1
fi

if ! jq -e '.error.code == "PlanUnavailable"' >/dev/null <<< "$stale_result"; then
  printf '%s\n' "$stale_result" >&2
  echo "Apply failed for an unexpected reason; stopping before refresh" >&2
  exit 1
fi

echo "Expected stale-plan rejection confirmed"
echo "Refreshing plan B and applying its equivalent replacement"
tofee apply "$plan_b_id" --refresh-stale-plan

echo "Refresh succeeded; inspecting before cleanup"
echo "Inspecting"
tofee show
echo "Cleaning up workspace"
tofee destroy --delete-workspace --auto-approve
