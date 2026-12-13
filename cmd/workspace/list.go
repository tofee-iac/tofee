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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"sigs.k8s.io/yaml"
)

const (
	OutputList = "list"
	OutputJSON = "json"
	OutputYAML = "yaml"
)

type workspaceList []workspaceData

func (w workspaceList) Render(writer io.Writer, format string) error {
	switch format {
	case OutputList:
		errs := make([]error, 0)

		if len(w) == 0 {
			_, e := fmt.Fprintln(writer, "No workspaces found")
			if e != nil {
				errs = append(errs, e)
			}
		}

		for _, a := range w {
			isActive := " "
			if a.Active {
				isActive = "*"
			}

			_, e := fmt.Fprintf(writer, "%s %s\n", isActive, a.Name)
			if e != nil {
				errs = append(errs, e)
			}
		}

		if len(errs) > 0 {
			return gh.FatalError{
				Cause: errors.Join(errs...),
				Msg:   "Error writing workspace list",
			}
		}

		return nil

	case OutputJSON:
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(w); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Error encoding JSON output",
			}
		}
		return nil

	case OutputYAML:
		data, err := yaml.Marshal(w)
		if err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Error encoding YAML output",
			}
		}

		if _, err = writer.Write(data); err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Error writing YAML output",
			}
		}
		return nil

	default:
		return gh.FatalError{
			Msg: fmt.Sprintf("unknown output type: %s", format),
		}
	}
}

type workspaceData struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func newListCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		Output string
	}

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Workspaces",
		Args:  cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if !slices.Contains([]string{OutputList, OutputJSON, OutputYAML}, opts.Output) {
				return gh.FatalError{
					Msg: fmt.Sprintf(
						"invalid output format %q: expected %s, %s or %s",
						opts.Output, OutputList, OutputJSON, OutputYAML,
					),
				}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			currentWorkspace, err := getWorkspaceName()
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Error getting current workspace",
				}
			}

			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			workflowList, err := getWorkflows(cmd.Context(), c, temporalOpts.Namespace, currentWorkspace)
			if err != nil {
				return err
			}

			return workflowList.Render(cmd.OutOrStdout(), opts.Output)
		},
	}

	viper.SetDefault("output", OutputList)
	cmd.Flags().StringVarP(
		&opts.Output, "output", "o",
		viper.GetString("output"), "Output format. One of (json, yaml, list)",
	)

	return cmd
}

func getWorkflows(ctx context.Context, c client.Client, namespace, currentWorkspace string) (workspaceList, error) {
	request := &workflowservice.ListWorkflowExecutionsRequest{
		Namespace: namespace,
		PageSize:  100,
		Query: fmt.Sprintf(
			"ExecutionStatus = 'Running' AND WorkflowType = '%s'",
			workflows.WorkflowNameStack,
		),
	}

	workflowList := make(workspaceList, 0)

	for {
		response, err := c.ListWorkflow(ctx, request)
		if err != nil {
			return nil, gh.FatalError{
				Cause: err,
				Msg:   "Unable to list workspaces",
			}
		}

		for _, info := range response.Executions {
			workspaceName, err := workflows.GetWorkspaceNameFromWorkflowID(info.Execution.WorkflowId)
			if err != nil {
				return nil, gh.FatalError{
					Cause: err,
					Msg:   "Error getting workspace name",
				}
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

	log.Info().Int("count", len(workflowList)).Str("selectedWorkspace", currentWorkspace).Msg("Workspace listing completed")
	return workflowList, nil
}
