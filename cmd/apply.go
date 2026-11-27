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
	"path/filepath"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
)

func checkFilePathValid(filePath string) (*string, error) {
	if filePath == "" {
		return nil, gh.FatalError{
			Msg: "File path is required",
		}
	}

	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   "Error resolving file path",
		}
	}

	return new(absPath), nil
}

// addFilePathFlag registers the --file-path flag shared by commands that read
// OpenTofu configuration.
func addFilePathFlag(cmd *cobra.Command, filePath *string) {
	viper.SetDefault("file_path", ".")
	cmd.Flags().StringVarP(
		filePath, "file-path", "f",
		viper.GetString("file_path"), "Path to Terraform files",
	)
}

// resolveFilePathFlag returns a PreRunE hook that validates the --file-path
// value and replaces it with its absolute path.
func resolveFilePathFlag(filePath *string) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			f, err := checkFilePathValid(*filePath)
			if err != nil {
				return err
			}

			*filePath = *f
		}

		return nil
	}
}

type applyCmdOpts struct {
	FilePath string
}

func applyCmd(opts *applyCmdOpts, temporalOpts *temporal.TemporalOpts) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		workspaceName := "default"

		var planID string
		if len(args) > 0 {
			planID = args[0]
		}

		result, err := updateStackWorkflow[workflows.ApplyResult](
			cmd.Context(),
			temporalOpts,
			workspaceName,
			workflows.StackWorkflowApplyUpdate,
			&workflows.ApplyInput{
				FilePath: opts.FilePath,
				PlanID:   planID,
			},
		)
		if err != nil {
			return err
		}

		fmt.Printf("%+v\n", result)

		return nil
	}
}

func newApplyCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts applyCmdOpts

	cmd := &cobra.Command{
		Use:     "apply [plan-id]",
		Short:   "Creates or updates infrastructure",
		Args:    cobra.MaximumNArgs(1),
		PreRunE: resolveFilePathFlag(&opts.FilePath),
		RunE:    applyCmd(&opts, temporalOpts),
	}

	addFilePathFlag(cmd, &opts.FilePath)

	return cmd
}
