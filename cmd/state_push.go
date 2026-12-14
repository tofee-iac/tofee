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
	"os"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
)

func newStatePushCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		commonOpts

		Force bool
	}

	cmd := &cobra.Command{
		Use:   "push <path>",
		Short: "Update workspace state from a local state file",
		Args:  cobra.ExactArgs(1),
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			return opts.preRunE(cmd, nil)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]

			data, err := os.ReadFile(path)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to read state file",
				}
			}

			return runStateMutation(
				cmd,
				temporalOpts,
				&opts.commonOpts,
				&workflows.ApplyInput{
					Push: &tofu.StatePushInput{
						State: data,
						Force: opts.Force,
					},
				},
				tofu.OperationStatePush,
			)
		},
	}

	opts.addExecutionFlags(cmd)

	cmd.Flags().BoolVar(
		&opts.Force, "force",
		viper.GetBool("force"), "Override state lineage and serial safeguards",
	)

	return cmd
}
