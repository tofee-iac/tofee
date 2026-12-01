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
	"github.com/tofee-iac/tofee/pkg/tofeeerrors"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/workflowservice/v1"
	"sigs.k8s.io/yaml"
)

type workspaceData struct {
	Name string `json:"name"`
}

func listOutput(w []workspaceData) error {
	for _, a := range w {
		fmt.Println(a.Name)
	}
	return nil
}

func jsonOutput(w []workspaceData) error {
	payload, err := json.Marshal(w)
	if err != nil {
		return err
	}
	fmt.Println(string(payload))
	return nil
}

func yamlOutput(w []workspaceData) error {
	payload, err := yaml.Marshal(w)
	if err != nil {
		return err
	}
	fmt.Println(string(payload))
	return nil
}

func newListCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		Output string
	}

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Workspaces",
		RunE: func(cmd *cobra.Command, args []string) error {
			var outputFn func([]workspaceData) error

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
					Msg:   tofeeerrors.ErrUnableToCreateClient,
				}
			}
			defer c.Close()

			request := &workflowservice.ListWorkflowExecutionsRequest{
				Namespace: temporalOpts.Namespace,
				PageSize:  1,
				Query:     "ExecutionStatus = 'Running'",
			}

			workflowList := make([]workspaceData, 0)

			for {
				response, err := c.ListWorkflow(cmd.Context(), request)
				if err != nil {
					return fmt.Errorf("list running workflows: %w", err)
				}

				for _, info := range response.Executions {
					workflowList = append(workflowList, workspaceData{
						Name: info.Execution.WorkflowId,
					})
				}

				if len(response.NextPageToken) == 0 {
					break
				}
				request.NextPageToken = response.NextPageToken
			}

			return outputFn(workflowList)
		},
	}

	viper.SetDefault("output", "list")
	cmd.Flags().StringVarP(
		&opts.Output, "output", "o",
		viper.GetString("output"), "Output format. One of (json, yaml, list)",
	)

	return cmd
}
