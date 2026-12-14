#!/bin/bash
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

export LOG_LEVEL=debug

echo "Planning destruction"
plan=$(go run ../../ plan --destroy -o json)

if jq -e '.hasChanges == false' >/dev/null <<< "$plan"; then
  echo "No changes."
  exit 0
fi

planID=$(jq -er '.planId // empty' <<< "$plan")

echo "Applying destroy plan \"${planID}\""
go run ../../ destroy "${planID}" --delete-workspace
