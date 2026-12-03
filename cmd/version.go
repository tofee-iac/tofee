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

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofu"
)

var (
	GitCommit = ""
	Version   = gh.Development
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Displays version information",
		Long: `Print version information for the CLI.

The output includes the version number and Git commit hash used to build the
binary, which can be helpful for debugging and support purposes.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			tofuVersion, err := tofu.Version(cmd.Context())
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Failed to get Tofu version",
				}
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(),
				"OpenTofu: %s\nVersion: %s\nGit commit: %s\n",
				tofuVersion,
				Version,
				GitCommit,
			)

			return nil
		},
	}
}
