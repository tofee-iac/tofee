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
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	temporal "github.com/zigflow/helpers"
)

func newListCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List resources in the state",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runListCmd(cmd, temporalOpts)
		},
	}

	return cmd
}

func runListCmd(cmd *cobra.Command, temporalOpts *temporal.TemporalOpts) error {
	workspaceName, err := tofee.GetWorkspaceName()
	if err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   "Unable to determine workspace name",
		}
	}

	c, err := tmprl.NewConnection(cmd, temporalOpts)
	if err != nil {
		return err
	}
	defer c.Close()

	logger := log.With().Str("workspace", workspaceName).Logger()
	logger.Info().Msg("Listing recorded state resources")

	rawState, err := readWorkspaceState(cmd, c, workspaceName)
	if err != nil {
		return err
	}

	addresses, err := tofu.StateAddresses(rawState)
	if err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   "Unable to list workspace resources",
		}
	}

	for _, address := range addresses {
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), address); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Unable to write resource list",
			}
		}
	}

	logger.Info().Int("resourceCount", len(addresses)).Msg("State resources listed")
	return nil
}
