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
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

func TestCommandRenderOptions(t *testing.T) {
	for _, tt := range []struct {
		name             string
		noColor, missing bool
	}{{name: "redirected output"}, {name: "explicit no color", noColor: true}, {name: "missing flag", missing: true}} {
		t.Run(tt.name, func(t *testing.T) {
			command := &cobra.Command{}
			if !tt.missing {
				command.PersistentFlags().Bool("no-color", tt.noColor, "")
			}
			var output bytes.Buffer
			opts, err := commandRenderOptions(command, &output)
			if tt.missing {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.False(t, opts.Color)
			}
		})
	}
}
