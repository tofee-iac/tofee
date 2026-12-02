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
	"os"
	"path/filepath"
	"slices"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/cmd/workspace"
	"github.com/tofee-iac/tofee/pkg/logging"
	"github.com/tofee-iac/tofee/pkg/tofeeerrors"
	"github.com/tofee-iac/tofee/pkg/tofu"
	temporal "github.com/zigflow/helpers"
)

type commonOpts struct {
	FilePath string
	Output   string
}

func (c *commonOpts) addFlags(cmd *cobra.Command) {
	viper.SetDefault("file_path", ".")
	cmd.Flags().StringVarP(
		&c.FilePath, "file-path", "f",
		viper.GetString("file_path"), "Path to Terraform files",
	)

	viper.SetDefault("output", tofu.OutputTable)
	cmd.Flags().StringVarP(
		&c.Output, "output", "o",
		viper.GetString("output"), fmt.Sprintf(
			"Output format: %s, %s, %s",
			tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML,
		),
	)
}

func (c *commonOpts) preRunE(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		f, err := checkFilePathValid(c.FilePath)
		if err != nil {
			return err
		}

		c.FilePath = *f
	}

	if !slices.Contains(tofu.OutputTypes, tofu.UIOutput(c.Output)) {
		return fmt.Errorf(
			"invalid output format %q: expected %s, %s or %s",
			c.Output, tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML,
		)
	}

	return nil
}

func (c *commonOpts) renderResult(cmd *cobra.Command, result *tofu.UIResult, operationErr error) error {
	result.Status = "succeeded"

	if operationErr != nil {
		log.Debug().Err(operationErr).Msg("Operation failed")
		result.Status = "failed"
		result.Error = tofeeerrors.OperationUIError(operationErr)

		events, err := tofeeerrors.ApplyFailureEvents(operationErr)
		if err != nil {
			log.Warn().Err(err).Msg("Unable to recover failed apply events")
		} else if events != nil {
			result.Events = events
		}
	}

	if err := result.Render(cmd.OutOrStdout(), tofu.UIOutput(c.Output)); err != nil {
		return err
	}

	if result.Error != nil {
		return gh.FatalError{Msg: result.Error.Message}
	}

	return nil
}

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

func newRootCmd() *cobra.Command {
	viper.AutomaticEnv()

	var opts struct {
		LogLevel     string
		temporalOpts *temporal.TemporalOpts
	}

	var runCommand *cobra.Command

	rootCmd := &cobra.Command{
		Use:           "tofee",
		Short:         "Durable infrastructure as code",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			log.Logger = logging.NewCommandLogger(
				cmd.ErrOrStderr(),
				cmd == runCommand,
			)

			level, err := zerolog.ParseLevel(opts.LogLevel)
			if err != nil {
				return err
			}
			zerolog.SetGlobalLevel(level)

			return nil
		},
	}

	viper.SetDefault("log_level", zerolog.InfoLevel.String())
	rootCmd.PersistentFlags().StringVarP(
		&opts.LogLevel, "log-level", "l",
		viper.GetString("log_level"), "Set log level",
	)

	temporalOpts := temporal.NewCobraOpts(rootCmd, &temporal.TemporalOpts{}, &temporal.CobraOpts{
		Persistent: true,
	})

	runCommand = newRunCmd(temporalOpts)

	rootCmd.AddCommand(
		newApplyCmd(temporalOpts),
		newPlanCmd(temporalOpts),
		runCommand,
		newVersionCmd(),
		workspace.New(temporalOpts),
	)

	return rootCmd
}

func Execute() {
	log.Logger = logging.NewCommandLogger(os.Stderr, false)

	if err := newRootCmd().Execute(); err != nil {
		os.Exit(gh.HandleFatalError(err))
	}
}
