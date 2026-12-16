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

package tofu

import (
	"bytes"
	"io"
	"strings"
)

type RenderOptions struct {
	Color bool
}

const (
	ansiReset     = "\x1b[0m"
	ansiBold      = "\x1b[1m"
	ansiGreen     = "\x1b[32m"
	ansiYellow    = "\x1b[33m"
	ansiRed       = "\x1b[31m"
	ansiBoldGreen = "\x1b[1;32m"
)

func (options RenderOptions) Bold(text string) string {
	if options.Color {
		return paint(text, ansiBold)
	}
	return text
}

func (r *UIResult) Render(writer io.Writer, format UIOutput, options ...RenderOptions) error {
	if format != OutputTable || len(options) == 0 || !options[0].Color {
		return r.renderPlain(writer, format)
	}
	// Add terminal styling after table alignment, without changing stored data.
	var output bytes.Buffer
	if err := r.renderPlain(&output, format); err != nil {
		return err
	}
	_, err := io.WriteString(writer, colorizeTable(output.String()))
	return err
}

func colorizeTable(text string) string {
	var output strings.Builder
	for _, line := range strings.SplitAfter(text, "\n") {
		content := strings.TrimSuffix(line, "\n")
		output.WriteString(colorizeLine(content))
		if strings.HasSuffix(line, "\n") {
			output.WriteByte('\n')
		}
	}
	return output.String()
}

func colorizeLine(line string) string {
	text := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(text)]
	switch {
	case strings.HasPrefix(text, "-/+"):
		return indent + paint("-", ansiRed) + "/" + paint("+", ansiGreen) + text[3:]
	case strings.HasPrefix(text, "+/-"):
		return indent + paint("+", ansiGreen) + "/" + paint("-", ansiRed) + text[3:]
	case strings.HasPrefix(text, "+ "):
		return indent + paint(text[:1], ansiGreen) + text[1:]
	case strings.HasPrefix(text, "~ "):
		return indent + paint(text[:1], ansiYellow) + text[1:]
	case strings.HasPrefix(text, "<= "):
		return indent + paint(text[:2], ansiYellow) + text[2:]
	case strings.HasPrefix(text, "Warning:"):
		return paint(line, ansiYellow)
	case strings.HasPrefix(text, "- "):
		return indent + paint(text[:1], ansiRed) + text[1:]
	case strings.HasPrefix(text, "Apply complete!"), strings.HasPrefix(text, "Workspace state refreshed."), text == "No changes.":
		return paint(line, ansiBoldGreen)
	case strings.HasSuffix(text, " failed."), strings.HasPrefix(text, "Reason:"), strings.HasPrefix(text, "Error:"):
		return paint(line, ansiRed)
	case strings.HasPrefix(text, "# "), strings.HasPrefix(text, "Plan:"),
		strings.HasPrefix(text, "Changes to Outputs:"), strings.HasPrefix(text, "Plan ID:"),
		strings.HasPrefix(text, "RESOURCE "), strings.HasPrefix(text, "OUTPUT "):
		return paint(line, ansiBold)
	default:
		return line
	}
}

func paint(text, style string) string {
	return style + text + ansiReset
}
