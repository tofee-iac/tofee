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
	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
)

func newRefreshCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "refresh",
		Short: "Use plan --refresh-only instead",
		RunE: func(cmd *cobra.Command, args []string) error {
			return gh.FatalError{
				Msg: "The refresh command is not supported. Use 'tofee plan --refresh-only' " +
					"to create a refresh-only plan, then 'tofee apply <plan-id>' to apply it.",
			}
		},
	}
}
