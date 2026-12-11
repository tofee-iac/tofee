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

	"go.temporal.io/sdk/activity"
)

type NotifyActivity string

func (n NotifyActivity) String() string {
	return string(n)
}

const (
	NotifyActivityNoop NotifyActivity = "notify.noop"
)

// @todo(sje): this is just a placeholder
type NotifyInput struct {
	Name string `json:"name"`
}

func logLine(actName NotifyActivity, msg string) string {
	return fmt.Sprintf("[%s]: %s", actName, msg)
}

func NotifyNoop(ctx context.Context, input *NotifyInput) error {
	logger := activity.GetLogger(ctx)

	logger.Info(logLine(NotifyActivityNoop, "Input received"), "input", input)

	return nil
}
