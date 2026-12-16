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
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"golang.org/x/term"
)

type singleByteReader struct {
	io.Reader
}

func (r singleByteReader) Read(buffer []byte) (int, error) {
	if len(buffer) > 1 {
		buffer = buffer[:1]
	}
	return r.Reader.Read(buffer)
}

func promptVariable(cmd *cobra.Command, stdin *os.File, variable tofu.VariablePrompt) (string, error) {
	if err := writeVariablePrompt(cmd, variable); err != nil {
		return "", gh.FatalError{Cause: err, Msg: "Unable to display variable prompt"}
	}
	var answer string
	var err error
	if variable.Sensitive || variable.Ephemeral {
		answer, err = readSensitiveVariable(stdin, cmd.ErrOrStderr())

		if _, writeErr := fmt.Fprintln(cmd.ErrOrStderr()); writeErr != nil {
			return "", gh.FatalError{
				Cause: writeErr,
				Msg:   "Unable to finish variable prompt",
			}
		}
	} else {
		answer, err = readVariableLine(stdin)
	}
	if err != nil {
		return "", gh.FatalError{
			Cause: err,
			Msg:   fmt.Sprintf("Unable to read required variable %q", variable.Name),
		}
	}
	return answer, nil
}

func readSensitiveVariable(
	stdin *os.File,
	output io.Writer,
) (answer string, retErr error) {
	fd := int(stdin.Fd())

	state, err := term.MakeRaw(fd)
	if err != nil {
		return "", err
	}

	defer func() {
		retErr = errors.Join(retErr, term.Restore(fd, state))
	}()

	terminal := term.NewTerminal(struct {
		io.Reader
		io.Writer
	}{
		Reader: singleByteReader{Reader: stdin},
		Writer: output,
	}, "")

	return terminal.ReadPassword("")
}

func writeVariablePrompt(cmd *cobra.Command, variable tofu.VariablePrompt) error {
	output := cmd.ErrOrStderr()
	options, err := commandRenderOptions(cmd, output)
	if err != nil {
		return err
	}
	name := "var." + variable.Name
	if variable.Ephemeral {
		name += " (ephemeral)"
	}
	var prompt strings.Builder
	fmt.Fprintf(&prompt, "\n%s\n", options.Bold(name))
	if variable.Description != "" {
		fmt.Fprintf(&prompt, "  %s\n", strings.ReplaceAll(variable.Description, "\n", "\n  "))
	}
	fmt.Fprintf(&prompt, "\n  %s ", options.Bold("Enter a value:"))
	_, err = io.WriteString(output, prompt.String())
	return err
}

func readVariableLine(input io.Reader) (string, error) {
	var answer strings.Builder
	var character [1]byte
	// Avoid buffering past the newline and consuming another prompt or approval.
	for {
		count, err := input.Read(character[:])
		if count > 0 {
			if character[0] == '\n' {
				return strings.TrimSuffix(answer.String(), "\r"), nil
			}
			answer.WriteByte(character[0])
		}
		if err != nil {
			return "", err
		}
	}
}
