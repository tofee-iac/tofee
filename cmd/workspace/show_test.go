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

package workspace

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofee"
)

func TestShowSelectedWorkspace(t *testing.T) {
	for _, name := range []string{tofee.DefaultWorkspaceName, testSelectedWorkspace} {
		t.Run(name, func(t *testing.T) {
			previous, err := tofee.TofeeDirPath()
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, tofee.SetTofeePath(previous)) })
			require.NoError(t, tofee.SetTofeePath(t.TempDir()))
			require.NoError(t, tofee.SetWorkspaceName(name))
			command := newShowCmd()
			reader, writer, err := os.Pipe()
			require.NoError(t, err)
			previousStdout := os.Stdout
			os.Stdout = writer
			t.Cleanup(func() { os.Stdout = previousStdout; assert.NoError(t, reader.Close()) })
			require.NoError(t, command.RunE(command, nil))
			require.NoError(t, writer.Close())
			data, readErr := io.ReadAll(reader)
			require.NoError(t, readErr)
			assert.Equal(t, name+"\n", string(data))
		})
	}
}
