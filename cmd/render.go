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
	"io"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofu"
)

func renderUIResult(cmd *cobra.Command, result *tofu.UIResult, writer io.Writer, format tofu.UIOutput) error {
	options, err := commandRenderOptions(cmd, writer)
	if err != nil {
		return err
	}
	return result.Render(writer, format, options)
}

func commandRenderOptions(cmd *cobra.Command, writer io.Writer) (tofu.RenderOptions, error) {
	noColor, err := cmd.Root().PersistentFlags().GetBool("no-color")
	if err != nil {
		return tofu.RenderOptions{}, err
	}
	return tofu.RenderOptions{Color: !noColor && terminalOutput(writer)}, nil
}

func terminalOutput(writer io.Writer) bool {
	file, ok := writer.(interface{ Fd() uintptr })
	return ok && (isatty.IsTerminal(file.Fd()) || isatty.IsCygwinTerminal(file.Fd()))
}
