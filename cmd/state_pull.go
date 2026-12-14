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
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
)

func newStatePullCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pull",
		Short: "Pull current state and output to stdout",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName, err := getWorkspaceName()
			if err != nil {
				return err
			}

			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			logger := log.With().Str("workspace", workspaceName).Logger()
			logger.Info().Msg("Pulling recorded workspace state")

			rawState, err := readWorkspaceState(cmd, c, workspaceName)
			if err != nil {
				return err
			}

			if _, err := cmd.OutOrStdout().Write(rawState); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to write workspace state",
				}
			}

			logger.Info().Int("stateBytes", len(rawState)).Msg("Workspace state exported")
			return nil
		},
	}

	return cmd
}

func readWorkspaceState(cmd *cobra.Command, c client.Client, workspaceName string) ([]byte, error) {
	response, err := c.QueryWorkflowWithOptions(
		cmd.Context(),
		&client.QueryWorkflowWithOptionsRequest{
			WorkflowID:           workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
			QueryType:            workflows.StackWorkflowReadStateQuery,
			QueryRejectCondition: enums.QUERY_REJECT_CONDITION_NOT_OPEN,
		},
	)
	if err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Unable to read state for workspace %q", workspaceName),
		}
	}
	if response.QueryRejected != nil {
		return nil, gh.FatalError{
			Msg: fmt.Sprintf("Workspace %q is no longer running", workspaceName),
		}
	}

	var rawState []byte
	if err := response.QueryResult.Get(&rawState); err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   "Unable to decode workspace state",
		}
	}

	return rawState, nil
}
