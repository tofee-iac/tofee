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
	"fmt"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofee"
)

func newSelectCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "select <workspace-name>",
		Short: "Select a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName := args[0]

			if err := tofee.SetWorkspaceName(workspaceName); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to set workspace name",
				}
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Workspace '%s' selected\n", workspaceName)
			return nil
		},
	}
}
