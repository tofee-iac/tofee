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
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/api/enums/v1"
	workflowpb "go.temporal.io/api/workflow/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"sigs.k8s.io/yaml"
)

func newPlanListCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		All           bool
		AllWorkspaces bool
		Output        string
	}

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List available plans",
		Args:  cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if !slices.Contains(tofu.OutputTypes, tofu.UIOutput(opts.Output)) {
				return fmt.Errorf(
					"invalid output format %q: expected %s, %s or %s",
					opts.Output, tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML,
				)
			}

			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			var workspace string
			if !opts.AllWorkspaces {
				var err error
				workspace, err = getWorkspaceName()
				if err != nil {
					return err
				}
			}

			c, err := tmprl.NewConnection(cmd, temporalOpts)
			if err != nil {
				return err
			}
			defer c.Close()

			log.Info().Str("workspace", workspace).Bool("allWorkspaces", opts.AllWorkspaces).Bool("all", opts.All).Msg("Listing plans")
			plans, err := getPlans(cmd.Context(), c, temporalOpts.Namespace, workspace, opts.All)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to list plans",
				}
			}

			log.Info().Int("count", len(plans)).Msg("Plan listing completed")
			return plans.Render(cmd.OutOrStdout(), tofu.UIOutput(opts.Output), opts.AllWorkspaces)
		},
	}

	cmd.Flags().BoolVarP(
		&opts.All, "all", "a",
		viper.GetBool("all"), "Include generating, failed and closed plans",
	)

	cmd.Flags().BoolVarP(
		&opts.AllWorkspaces, "all-workspaces", "A",
		viper.GetBool("all_workspaces"), "Include plans from all workspaces",
	)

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

type PlanList []*PlanData

func (p PlanList) Render(writer io.Writer, format tofu.UIOutput, showWorkspace bool) error {
	switch format {
	case tofu.OutputTable:
		if len(p) == 0 {
			_, err := fmt.Fprintln(writer, "No matching plans found")
			return err
		}

		table := tabwriter.NewWriter(writer, 0, 4, 2, ' ', 0)

		header := "PLAN ID\tMODE\tPHASE\tCREATED"
		if showWorkspace {
			header = "WORKSPACE\t" + header
		}

		if _, err := fmt.Fprintln(table, header); err != nil {
			return err
		}

		for _, plan := range p {
			if showWorkspace {
				if _, err := fmt.Fprintf(table, "%s\t", plan.Workspace); err != nil {
					return err
				}
			}

			if _, err := fmt.Fprintf(
				table,
				"%s\t%s\t%s\t%s\n",
				plan.PlanID,
				plan.Mode,
				plan.Phase,
				plan.CreatedAt.Format(time.RFC3339),
			); err != nil {
				return err
			}
		}

		return table.Flush()

	case tofu.OutputJSON:
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(p)

	case tofu.OutputYAML:
		data, err := yaml.Marshal(p)
		if err != nil {
			return fmt.Errorf("encode YAML output: %w", err)
		}

		_, err = writer.Write(data)
		return err

	default:
		return fmt.Errorf("unsupported output format: %q", format)
	}
}

type PlanData struct {
	PlanID          string    `json:"planId"`
	RunID           string    `json:"runId"`
	Workspace       string    `json:"workspace"`
	Mode            string    `json:"mode"`
	Phase           string    `json:"phase"`
	RevisionID      string    `json:"revisionId,omitempty"`
	ExecutionStatus string    `json:"executionStatus"`
	CreatedAt       time.Time `json:"createdAt"`
}

func getPlans(ctx context.Context, c client.Client, namespace, workspace string, all bool) (PlanList, error) {
	query := fmt.Sprintf("WorkflowType = '%s'", workflows.WorkflowNamePlan)

	// If workspace not specified, treat as "all workspaces"
	if workspace != "" {
		query += fmt.Sprintf(" AND %s = '%s'", tofee.SA_PLAN_WORKSPACE, strings.ReplaceAll(workspace, "'", "''"))
	}

	if !all {
		query += fmt.Sprintf(" AND ExecutionStatus = 'Running' AND %s = '%s'", tofee.SA_PHASE, tofee.PhaseReady)
	}

	request := &workflowservice.ListWorkflowExecutionsRequest{
		Namespace: namespace,
		PageSize:  100,
		Query:     query,
	}

	plans := make(PlanList, 0)

	for {
		response, err := c.ListWorkflow(ctx, request)
		if err != nil {
			return nil, fmt.Errorf("list plan workflows: %w", err)
		}

		for _, info := range response.Executions {
			plan, err := planFromWorkflow(info)
			if err != nil {
				return nil, err
			}

			plans = append(plans, plan)
		}

		if len(response.NextPageToken) == 0 {
			break
		}

		request.NextPageToken = response.NextPageToken
	}

	slices.SortFunc(plans, func(a, b *PlanData) int {
		if order := b.CreatedAt.Compare(a.CreatedAt); order != 0 {
			return order
		}

		return strings.Compare(a.PlanID, b.PlanID)
	})

	return plans, nil
}

func planFromWorkflow(info *workflowpb.WorkflowExecutionInfo) (*PlanData, error) {
	plan := &PlanData{
		PlanID:          info.GetExecution().GetWorkflowId(),
		RunID:           info.GetExecution().GetRunId(),
		ExecutionStatus: info.GetStatus().String(),
		CreatedAt:       info.GetStartTime().AsTime().UTC(),
	}

	fields := []struct {
		key    tofee.AttributeName
		target *string
	}{
		{
			key:    tofee.SA_PLAN_WORKSPACE,
			target: &plan.Workspace,
		},
		{
			key:    tofee.SA_PLAN_MODE,
			target: &plan.Mode,
		},
		{
			key:    tofee.SA_PHASE,
			target: &plan.Phase,
		},
		{
			key:    tofee.SA_REVISION_ID,
			target: &plan.RevisionID,
		},
	}

	for _, field := range fields {
		payload := info.GetSearchAttributes().GetIndexedFields()[field.key.String()]
		if payload == nil {
			continue
		}

		if err := converter.GetDefaultDataConverter().FromPayload(
			payload,
			field.target,
		); err != nil {
			return nil, fmt.Errorf(
				"decode %s for plan %q: %w",
				field.key,
				plan.PlanID,
				err,
			)
		}
	}

	// Closed executions can retain a phase recorded before they failed.
	switch info.GetStatus() {
	case enums.WORKFLOW_EXECUTION_STATUS_RUNNING:
		// Keep the recorded phase.
	case enums.WORKFLOW_EXECUTION_STATUS_COMPLETED:
		plan.Phase = tofee.PhaseClosed.String()
	default:
		plan.Phase = strings.ToLower(info.GetStatus().String())
	}

	return plan, nil
}
