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
	"os"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/cmd/workspace"
	"github.com/tofee-iac/tofee/pkg/logging"
	temporal "github.com/zigflow/helpers"
)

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
