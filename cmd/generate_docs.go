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

	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
	"github.com/spf13/viper"
)

func newGenerateDocsCmd() *cobra.Command {
	var directory string

	cmd := &cobra.Command{
		Use:    "generate-docs",
		Short:  "Generate the CLI command reference",
		Hidden: true,
		Args:   cobra.NoArgs,
		// Override the parent pre-run
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			// Generate documented defaults without local settings or credentials.
			os.Clearenv()
			viper.Reset()

			root, _ := newRootCmd()
			root.DisableAutoGenTag = true
			root.InitDefaultCompletionCmd()
			root.InitDefaultVersionFlag()

			if err := os.MkdirAll(directory, 0o755); err != nil {
				return fmt.Errorf("create documentation directory: %w", err)
			}

			if err := doc.GenMarkdownTree(root, directory); err != nil {
				return fmt.Errorf("generate CLI documentation: %w", err)
			}

			return nil
		},
	}

	cmd.Flags().StringVar(
		&directory, "directory", "docs/cli",
		"Directory for generated CLI documentation",
	)

	return cmd
}
