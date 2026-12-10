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
	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofee"
	temporal "github.com/zigflow/helpers"
)

func getWorkspaceName() (string, error) {
	workspaceName, err := tofee.GetWorkspaceName()
	if err != nil {
		return "", gh.FatalError{
			Cause: err,
			Msg:   "Unable to determine workspace name",
		}
	}

	return workspaceName, nil
}

func New(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "workspace",
		Short: "Workspace management",
	}

	rootCmd.AddCommand(
		newDeleteCmd(temporalOpts),
		newDriftCmd(temporalOpts),
		newListCmd(temporalOpts),
		newNewCmd(temporalOpts),
		newSelectCmd(temporalOpts),
		newShowCmd(),
	)

	return rootCmd
}
