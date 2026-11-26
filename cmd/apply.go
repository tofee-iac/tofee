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
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/pkg/errors"
	"github.com/tofee-iac/tofee/pkg/logging"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/contrib/workflowstreams"
	"go.temporal.io/sdk/converter"
)

func newApplyCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	var opts struct {
		FilePath string
	}

	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Creates or updates infrastructure",
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if opts.FilePath == "" {
				return gh.FatalError{
					Msg: "File path is required",
				}
			}

			absPath, err := filepath.Abs(opts.FilePath)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Error resolving file path",
				}
			}
			opts.FilePath = absPath

			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceName := "default"

			c, err := temporal.NewConnection(
				append(
					temporal.ParseCobraOpts(temporalOpts),
					temporal.WithZerolog(&log.Logger),
				)...,
			)
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   errors.ErrUnableToCreateClient,
				}
			}
			defer c.Close()

			stream := workflowstreams.NewClient(c, workspaceName, workflowstreams.Options{})
			dc := converter.GetDefaultDataConverter()

			updateOptions := client.UpdateWorkflowOptions{
				Args: []any{
					&workflows.ApplyInput{
						FilePath: opts.FilePath,
					},
				},
				UpdateName:   workflows.StackWorkflowApplyUpdate,
				WaitForStage: client.WorkflowUpdateStageAccepted,
			}

			startWorkflowOp := c.NewWithStartWorkflowOperation(
				workflows.StackStartWorkflowOptions(workspaceName),
				workflows.StackWorkflow,
				nil,
			)

			handler, err := c.UpdateWithStartWorkflow(cmd.Context(), client.UpdateWithStartWorkflowOptions{
				StartWorkflowOperation: startWorkflowOp,
				UpdateOptions:          updateOptions,
			})
			if err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to update workflow",
				}
			}

			if err := logging.NewStreams(cmd.Context(), stream, dc, handler.UpdateID()); err != nil {
				return err
			}

			var result *workflows.ApplyResult
			if err := handler.Get(cmd.Context(), &result); err != nil {
				return gh.FatalError{
					Cause: err,
					Msg:   "Unable to get update result",
				}
			}

			fmt.Printf("%+v\n", result)

			return nil
		},
	}

	viper.SetDefault("file_path", ".")
	cmd.Flags().StringVarP(
		&opts.FilePath, "file-path", "f",
		viper.GetString("file_path"), "Path to Terraform files",
	)

	return cmd
}
