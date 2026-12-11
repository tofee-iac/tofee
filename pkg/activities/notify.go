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

package activities

import (
	"context"
	"fmt"

	"github.com/tofee-iac/tofee/pkg/tofee"
	"go.temporal.io/sdk/activity"
)

type NotifyActivity string

func (n NotifyActivity) String() string {
	return string(n)
}

const (
	NotifyActivityNoop NotifyActivity = "notify.noop"
)

func logLine(actName NotifyActivity, msg string) string {
	return fmt.Sprintf("[%s]: %s", actName, msg)
}

// NotifyNoop is a simple function that writes the change to the Worker's log.
// This isn't really designed for production use, but to show how this could
// notify about the change and what data is available
func NotifyNoop(ctx context.Context, input *tofee.DriftData) error {
	logger := activity.GetLogger(ctx)

	logger.Info(logLine(NotifyActivityNoop, "Input received"),
		"hasChanges", input.HasChanges,
		"outputChanges", input.OutputChanges,
		"planId", input.PlanID,
		"resourceChanges", input.ResourceChanges,
		"revisionId", input.RevisionID,
		"workspaceId", input.WorkspaceID,
		"workspaceName", input.WorkspaceName,
	)

	return nil
}
