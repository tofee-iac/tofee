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
	"encoding/json"
	"fmt"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/workflowservice/v1"
	"sigs.k8s.io/yaml"
)

type workspaceData struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func listOutput(cmd *cobra.Command, w []workspaceData) error {
	for _, a := range w {
		isActive := " "
		if a.Active {
			isActive = "*"
		}

		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s %s\n", isActive, a.Name)
	}
	return nil
}

func jsonOutput(cmd *cobra.Command, w []workspaceData) error {
	payload, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s\n", payload)
	return nil
}

func yamlOutput(cmd *cobra.Command, w []workspaceData) error {
	payload, err := yaml.Marshal(w)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s", payload)
	return nil
}

func newListCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		Output string
	}

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Workspaces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			currentWorkspace, err := getWorkspaceName()
			if err != nil {
				return err
			}

			var outputFn func(*cobra.Command, []workspaceData) error

			switch opts.Output {
			case "list":
				outputFn = listOutput
			case "json":
				outputFn = jsonOutput
			case "yaml":
				outputFn = yamlOutput
			default:
				return fmt.Errorf("unknown output type: %s", opts.Output)
			}

			c, err := temporal.NewConnection(
				append(
					temporal.ParseCobraOpts(temporalOpts),
					temporal.WithZerolog(&log.Logger),
				)...,
			)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   tofee.ErrUnableToCreateClient,
				}
			}
			defer c.Close()

			request := &workflowservice.ListWorkflowExecutionsRequest{
				Namespace: temporalOpts.Namespace,
				PageSize:  1,
				Query: fmt.Sprintf(
					"ExecutionStatus = 'Running' AND WorkflowType = '%s'",
					workflows.WorkflowNameStack,
				),
			}

			workflowList := make([]workspaceData, 0)

			for {
				response, err := c.ListWorkflow(cmd.Context(), request)
				if err != nil {
					return fmt.Errorf("list running workflows: %w", err)
				}

				for _, info := range response.Executions {
					workspaceName, err := workflows.GetWorkspaceNameFromWorkflowID(info.Execution.WorkflowId)
					if err != nil {
						return fmt.Errorf("error getting workspace name: %w", err)
					}

					workflowList = append(workflowList, workspaceData{
						Name:   workspaceName,
						Active: workspaceName == currentWorkspace,
					})
				}

				if len(response.NextPageToken) == 0 {
					break
				}
				request.NextPageToken = response.NextPageToken
			}

			return outputFn(cmd, workflowList)
		},
	}

	viper.SetDefault("output", "list")
	cmd.Flags().StringVarP(
		&opts.Output, "output", "o",
		viper.GetString("output"), "Output format. One of (json, yaml, list)",
	)

	return cmd
}
