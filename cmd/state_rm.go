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
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
)

func newStateRemoveCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts commonOpts

	cmd := &cobra.Command{
		Use:   "rm <address>...",
		Short: "Forget resources without destroying them",
		Args:  cobra.MinimumNArgs(1),
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			return opts.preRunE(cmd, nil)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStateMutation(
				cmd,
				temporalOpts,
				&opts,
				&workflows.ApplyInput{RemoveAddresses: args},
				tofu.OperationStateRemove,
			)
		},
	}

	opts.addExecutionFlags(cmd)

	return cmd
}
