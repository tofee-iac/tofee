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
	"context"
	"encoding/json"
	"fmt"
	"io"
)

func (t *Tofu) showPlan(
	ctx context.Context,
	workspaceName, workingDir, planFile string,
	variableArgs []string,
	stderr io.Writer,
) (json.RawMessage, error) {
	args := []string{FlagChdir, workingDir, "show", FlagJSON}
	args = append(args, variableArgs...)
	args = append(args, planFile)

	// The plan document contains sensitive values; never stream it as progress.
	output, err := t.tofuCmd(ctx, workspaceName, nil, stderr, args...)
	if err != nil {
		return nil, fmt.Errorf("show saved plan: %w", err)
	}

	var details json.RawMessage
	if err := json.Unmarshal(output.Stdout.Bytes(), &details); err != nil {
		return nil, fmt.Errorf("decode saved plan details: %w", err)
	}
	return details, nil
}
