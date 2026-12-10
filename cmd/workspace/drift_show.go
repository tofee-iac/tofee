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
	"io"
	"slices"
	"text/tabwriter"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"sigs.k8s.io/yaml"
)

func newDriftShowCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		Output string
	}

	cmd := &cobra.Command{
		Use:   "show",
		Short: "Display the workspace drift policy",
		Args:  cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, as []string) error {
			if !slices.Contains(tofu.OutputTypes, tofu.UIOutput(opts.Output)) {
				return gh.FatalError{
					Msg: fmt.Sprintf(
						"invalid output format %q: expected %s, %s or %s",
						opts.Output, tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML,
					),
				}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName, err := getWorkspaceName()
			if err != nil {
				return err
			}

			workflowID := workflows.GetWorkflowIDFromWorkspaceName(workspaceName)

			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			response, err := c.QueryWorkflowWithOptions(
				cmd.Context(),
				&client.QueryWorkflowWithOptionsRequest{
					WorkflowID:           workflowID,
					QueryType:            workflows.StackWorkflowReadDriftQuery,
					QueryRejectCondition: enums.QUERY_REJECT_CONDITION_NOT_OPEN,
				},
			)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to read drift policy",
				}
			}

			if response.QueryRejected != nil {
				return gh.FatalError{
					Msg: "The selected workspace is no longer running.",
				}
			}

			var policy *workflows.DriftPolicy
			if err := response.QueryResult.Get(&policy); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to decode drift policy",
				}
			}

			output := &driftPolicyOutput{
				Enabled: policy != nil,
				Policy:  policy,
			}

			return output.Render(cmd.OutOrStdout(), tofu.UIOutput(opts.Output))
		},
	}

	viper.SetDefault("output", tofu.OutputTable)
	cmd.Flags().StringVarP(
		&opts.Output, "output", "o",
		viper.GetString("output"), fmt.Sprintf(
			"Output format: %s, %s, %s",
			tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML,
		),
	)

	return cmd
}

type driftPolicyOutput struct {
	Enabled bool                   `json:"enabled"`
	Policy  *workflows.DriftPolicy `json:"policy,omitempty"`
}

func (o *driftPolicyOutput) Render(writer io.Writer, format tofu.UIOutput) error {
	switch format {
	case tofu.OutputTable:
		return o.renderTable(writer)

	case tofu.OutputJSON:
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(o)

	case tofu.OutputYAML:
		data, err := yaml.Marshal(o)
		if err != nil {
			return fmt.Errorf("encode drift policy YAML: %w", err)
		}

		_, err = writer.Write(data)
		return err

	default:
		return fmt.Errorf("unsupported output format: %q", format)
	}
}

func (o *driftPolicyOutput) renderTable(writer io.Writer) error {
	if o.Policy == nil {
		_, err := fmt.Fprintln(writer, "Drift detection disabled.")
		return err
	}

	policy := o.Policy

	data := fmt.Appendf(
		nil,
		"SETTING\tVALUE\n"+
			"Status\tenabled\n"+
			"Schedule\t%s\n"+
			"Timezone\tUTC\n"+
			"Mode\t%s\n"+
			"Source\t%s\n",
		policy.Schedule,
		policy.Mode,
		policy.FilePath,
	)

	if len(policy.AlertDestinations) == 0 {
		data = append(data, "Alert destinations\t(none)\n"...)
	} else {
		for _, destination := range policy.AlertDestinations {
			data = fmt.Appendf(data, "Alert destination\t%s\n", destination)
		}
	}

	data = fmt.Appendf(data, "Version\t%s\n", policy.Version)

	table := tabwriter.NewWriter(writer, 0, 4, 2, ' ', 0)

	if _, err := table.Write(data); err != nil {
		return err
	}

	return table.Flush()
}
