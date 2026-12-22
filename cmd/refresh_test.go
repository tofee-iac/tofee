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

package cmd

import (
	"fmt"
	"testing"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefreshGuidance(t *testing.T) {
	for _, args := range [][]string{nil, {testCLIResource}} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			command := newRefreshCmd()
			err := command.RunE(command, args)
			var fatal gh.FatalError
			require.ErrorAs(t, err, &fatal)
			assert.Contains(t, fatal.Msg, "plan --refresh-only")
			assert.Contains(t, fatal.Msg, "apply <plan-id>")
		})
	}
}
