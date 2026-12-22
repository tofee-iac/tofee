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
	"os"
	"path/filepath"
	"time"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/utils"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

type planExportOpts struct {
	Directory string
}

type metadata struct {
	VariableEnvironment map[string]string   `json:"variableEnvironment"`
	FormatVersion       int                 `json:"formatVersion"`
	PlanID              string              `json:"planId"`
	Workspace           string              `json:"workspace"`
	RevisionID          string              `json:"revisionId"`
	Mode                string              `json:"mode"`
	Variables           tofu.VariableInputs `json:"variables,omitempty"`
	CreatedAt           time.Time           `json:"createdAt"`
	ExportedAt          time.Time           `json:"exportedAt"`
}

func newPlanExportCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts planExportOpts

	cmd := &cobra.Command{
		Use:   "export <plan-id>",
		Short: "Export a plan",
		Long: `Export a plan representing what it looked like at the point it was
created. This represents a snapshot in time, not a contract that it
can still be applied.`,
		Args: cobra.ExactArgs(1),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			// Reject if folder exists
			abs, err := filepath.Abs(opts.Directory)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Cannot find directory's absolute path",
				}
			}

			exists, err := utils.DirectoryExists(abs)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Cannot check if directory exists",
				}
			}
			if exists {
				return gh.FatalError{
					Msg: fmt.Sprintf("Directory already exists: %s", abs),
				}
			}

			opts.Directory = abs

			return nil
		},
		RunE: runPlanExportCmd(temporalOpts, &opts),
	}

	viper.SetDefault("directory", "./plan")
	cmd.Flags().StringVarP(
		&opts.Directory, "directory", "d",
		viper.GetString("directory"), "Directory to export the plan to.",
	)

	return cmd
}

func getPlan(ctx context.Context, c client.Client, planID, namespace, workspace string, all bool) (*PlanData, error) {
	list, err := getPlans(ctx, c, namespace, workspace, all)
	if err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   "Unable to list plans",
		}
	}

	var plan *PlanData
	for _, item := range list {
		if item.PlanID == planID {
			if plan != nil {
				return nil, gh.FatalError{
					Msg: fmt.Sprintf("Multiple plans matched plan ID: %s", planID),
				}
			}
			plan = item
		}
	}
	if plan == nil {
		return nil, gh.FatalError{
			Msg: fmt.Sprintf("Plan not found: %s", planID),
		}
	}

	return plan, nil
}

func getPlanState(ctx context.Context, c client.Client, planID, runID string) (*workflows.PlanState, error) {
	response, err := c.QueryWorkflow(
		ctx,
		planID,
		runID,
		workflows.PlanWorkflowGetPlanQuery,
	)
	if err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Unable to retrieve plan: %s", planID),
		}
	}

	var data workflows.PlanState
	if err := response.Get(&data); err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Unable to decode plan: %s", planID),
		}
	}

	if len(data.Plan) == 0 || len(data.Snapshot) == 0 {
		return nil, gh.FatalError{
			Msg: fmt.Sprintf("Plan has no complete artifacts to export: %s", planID),
		}
	}

	return &data, nil
}

func runPlanExportCmd(temporalOpts *temporal.TemporalOpts, opts *planExportOpts) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		planID := args[0]

		workspace, err := getWorkspaceName()
		if err != nil {
			return err
		}

		c, err := tmprl.NewConnection(cmd, temporalOpts)
		if err != nil {
			return err
		}
		defer c.Close()

		return opts.run(cmd, c, temporalOpts.Namespace, workspace, planID)
	}
}

func (opts *planExportOpts) run(cmd *cobra.Command, c client.Client, namespace, workspace, planID string) error {
	l := log.With().Str("workspace", workspace).Str("planId", planID).Str("directory", opts.Directory).Logger()
	// Search for the plan - reject if not found or not ready, but allow everything else
	l.Info().Msg("Finding plan")
	plan, err := getPlan(cmd.Context(), c, planID, namespace, workspace, true)
	if err != nil {
		return err
	}

	l.Info().Msg("Retrieving plan artifacts")
	data, err := getPlanState(cmd.Context(), c, plan.PlanID, plan.RunID)
	if err != nil {
		return err
	}

	l.Info().Int("planBytes", len(data.Plan)).Int("snapshotBytes", len(data.Snapshot)).
		Int("variableInputCount", len(data.Variables)).Msg("Plan artifacts retrieved")

	// Create a folder in format <directory>
	l.Info().Msg("Preparing directory")
	if err := os.MkdirAll(opts.Directory, 0o755); err != nil {
		l.Error().Err(err).Msg("Error creating directory")
		return gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Error creating directory: %s", opts.Directory),
		}
	}

	// Decompress the snapshot to <directory>/configuration
	configurationDir := filepath.Join(opts.Directory, "configuration")
	l = l.With().Str("configurationDir", configurationDir).Logger()

	l.Info().Msg("Extracting configuration snapshot")
	if err := os.Mkdir(configurationDir, 0o700); err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Error creating configuration directory: %s", configurationDir),
		}
	}

	if err := tofee.RestoreSnapshot(cmd.Context(), configurationDir, data.Snapshot); err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Error extracting configuration snapshot: %s", configurationDir),
		}
	}

	// Save the plan binary
	planFile := filepath.Join(opts.Directory, tofu.PlanFile)
	if err := os.WriteFile(planFile, data.Plan, 0o600); err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Error writing plan to file: %s", planFile),
		}
	}

	// Create metadata.json
	m := metadata{
		FormatVersion:       1,
		PlanID:              plan.PlanID,
		Workspace:           plan.Workspace,
		RevisionID:          plan.RevisionID,
		Mode:                plan.Mode,
		Variables:           data.Variables,
		VariableEnvironment: data.VariableEnvironment,
		CreatedAt:           plan.CreatedAt,
		ExportedAt:          time.Now().UTC(),
	}
	metadataJSON, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   "Unable to encode plan export metadata",
		}
	}

	metadataFile := filepath.Join(opts.Directory, "metadata.json")
	l.Debug().Str("file", metadataFile).Msg("Writing plan export metadata")

	if err := os.WriteFile(metadataFile, append(metadataJSON, '\n'), 0o600); err != nil {
		return gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Error writing metadata to file: %s", metadataFile),
		}
	}

	l.Info().Msg("Plan export completed")

	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Tofee plan exported to %s\n", opts.Directory)
	return err
}
