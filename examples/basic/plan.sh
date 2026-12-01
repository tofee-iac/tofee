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


set -e

export LOG_LEVEL=debug

echo "Planning changes"
planID=$(go run ../../ plan -o json | jq -r '.planId')

echo "Waiting for plan \"${planID}\" to become available"

until [[ "$(temporal workflow query -w "$planID" --type getPlan -o json |
  jq -r '.queryResult[0].isReady')" == "true" ]]; do
  echo -n '.'
  sleep 1
done

echo ""

echo "Applying plan \"${planID}\""
go run ../../ apply "${planID}"
