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
	"encoding/json"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofu"
	temporal "github.com/zigflow/helpers"
)

func newStateShowCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "show <address>",
		Short: "Show a resource instance as raw state JSON",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			address := args[0]

			workspaceName, err := getWorkspaceName()
			if err != nil {
				return err
			}

			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			logger := log.With().
				Str("workspace", workspaceName).
				Str("address", address).
				Logger()
			logger.Info().Msg("Reading recorded resource instance")

			rawState, err := readWorkspaceState(cmd, c, workspaceName)
			if err != nil {
				return err
			}

			instance, err := tofu.StateInstance(rawState, address)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   err.Error(),
				}
			}

			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			if err := encoder.Encode(instance); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to write resource instance",
				}
			}

			logger.Info().Msg("Resource instance displayed")
			return nil
		},
	}

	return cmd
}
