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
	"runtime"
	"slices"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/cmd/workspace"
	"github.com/tofee-iac/tofee/pkg/tofeeerrors"
	"github.com/tofee-iac/tofee/pkg/tofu"
	temporal "github.com/zigflow/helpers"
	"gopkg.in/natefinch/lumberjack.v2"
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

func logPath() (string, error) {
	switch runtime.GOOS {
	case "windows":
		dir, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("resolve local app data directory: %w", err)
		}
		return filepath.Join(dir, "tofee", "logs", "tofee.log"), nil

	case "darwin":
		dir, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		return filepath.Join(dir, "Library", "Logs", "tofee", "tofee.log"), nil

	default:
		// XDG paths must be absolute; ignore relative values.
		if dir := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(dir) {
			return filepath.Join(dir, "tofee", "tofee.log"), nil
		}

		dir, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		return filepath.Join(dir, ".local", "state", "tofee", "tofee.log"), nil
	}
}

func newRootCmd() (cmd *cobra.Command, closeLogger func() error) {
	viper.AutomaticEnv()

	var opts struct {
		LogLevel     string
		temporalOpts *temporal.TemporalOpts
	}

	var runCommand *cobra.Command

	logWriterClose := func() error {
		return nil
	}

	rootCmd := &cobra.Command{
		Use:           "tofee",
		Short:         "Durable infrastructure as code",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd != runCommand {
				f, err := logPath()
				if err != nil {
					return gh.FatalError{
						Cause: err,
						Msg:   "Unable to determine log file path",
					}
				}

				writer := &lumberjack.Logger{
					Filename:   f,
					MaxSize:    10, // MB
					MaxBackups: 3,
					MaxAge:     7, // Days
					Compress:   true,
				}
				logWriterClose = writer.Close

				log.Logger = zerolog.New(writer).With().Timestamp().Logger()
			}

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

	return rootCmd, func() error {
		return logWriterClose()
	}
}

func Execute() {
	rootCmd, closeLogger := newRootCmd()

	exitCode := gh.HandleFatalError(rootCmd.Execute())
	_ = closeLogger()

	if exitCode != 0 {
		os.Exit(exitCode)
	}
}
