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
	"github.com/spf13/cobra"
	temporal "github.com/zigflow/helpers"
)

func newStateCmd(temporalOpts *temporal.TemporalOpts) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "state",
		Short: "Advanced state management",
	}

	rootCmd.AddCommand(
		newListCmd(temporalOpts),
		newStateMoveCmd(temporalOpts),
		newStatePullCmd(temporalOpts),
		newStatePushCmd(temporalOpts),
		newStateReplaceProviderCmd(temporalOpts),
		newStateRemoveCmd(temporalOpts),
		newStateShowCmd(temporalOpts),
	)

	return rootCmd
}
