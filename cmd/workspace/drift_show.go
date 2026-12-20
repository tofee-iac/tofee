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
	"strings"
	"text/tabwriter"

	"github.com/rs/zerolog/log"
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

type driftPolicyOutput struct {
	Enabled bool                   `json:"enabled"`
	Policy  *workflows.DriftPolicy `json:"policy,omitempty"`
}

func (d driftPolicyOutput) Render(writer io.Writer, format tofu.UIOutput) error {
	switch format {
	case tofu.OutputTable:
		if !d.Enabled {
			_, err := fmt.Fprintln(writer, "Drift detection is disabled.")
			return err
		}

		table := tabwriter.NewWriter(writer, 0, 4, 2, ' ', 0)
		_, err := fmt.Fprintf(
			table,
			"WORKSPACE\t%s\nSCHEDULE\t%s\nTIMEZONE\tUTC\nJITTER\t%s\nMODE\t%s\n"+
				"NOTIFY TARGETS\t%s\nTIMEOUT\t%s\nHEARTBEAT TIMEOUT\t%s\n",
			d.Policy.WorkspaceName,
			d.Policy.Schedule,
			d.Policy.Jitter,
			d.Policy.Mode,
			strings.Join(d.Policy.NotifyTargets, ", "),
			d.Policy.GetTimeout(),
			d.Policy.GetHeartbeatTimeout(),
		)
		if err != nil {
			return err
		}
		return table.Flush()

	case tofu.OutputJSON:
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(d)

	case tofu.OutputYAML:
		data, err := yaml.Marshal(d)
		if err != nil {
			return fmt.Errorf("encode drift policy: %w", err)
		}
		_, err = writer.Write(data)
		return err

	default:
		return fmt.Errorf("unsupported output format: %q", format)
	}
}

func newDriftShowCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show drift detection configuration for the selected workspace",
		Args:  cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if !slices.Contains(tofu.OutputTypes, tofu.UIOutput(output)) {
				return fmt.Errorf("unsupported output format: %q", output)
			}
			return nil
		},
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

			response, err := c.QueryWorkflowWithOptions(
				cmd.Context(),
				&client.QueryWorkflowWithOptionsRequest{
					WorkflowID:           workflows.GetWorkflowIDFromWorkspaceName(workspaceName),
					QueryType:            workflows.StackWorkflowReadDriftQuery,
					QueryRejectCondition: enums.QUERY_REJECT_CONDITION_NOT_OPEN,
				},
			)
			if err != nil {
				return driftCommandError("Unable to read drift policy", err)
			}
			if response.QueryRejected != nil {
				return fmt.Errorf("workspace %q is no longer running", workspaceName)
			}

			var policy *workflows.DriftPolicy
			if err := response.QueryResult.Get(&policy); err != nil {
				return fmt.Errorf("decode drift policy: %w", err)
			}

			log.Info().Str("workspace", workspaceName).Bool("enabled", policy != nil).Msg("Drift policy retrieved")
			return (driftPolicyOutput{
				Enabled: policy != nil,
				Policy:  policy,
			}).Render(cmd.OutOrStdout(), tofu.UIOutput(output))
		},
	}

	viper.SetDefault("output", tofu.OutputTable)
	cmd.Flags().StringVarP(
		&output, "output", "o",
		viper.GetString("output"), "Output format: table, json or yaml",
	)

	return cmd
}
