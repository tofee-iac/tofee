/*
 * Copyright 2026 Toforal authors <https://github.com/toforal/toforal/graphs/contributors>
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

package logging

import (
	"fmt"
	"io"

	"github.com/rs/zerolog"
)

func NewCommandLogger(out io.Writer, worker bool) zerolog.Logger {
	if worker {
		return zerolog.New(out).With().Timestamp().Logger()
	}

	return zerolog.New(zerolog.ConsoleWriter{
		Out:     out,
		NoColor: true,
		PartsExclude: []string{
			zerolog.TimestampFieldName,
		},
		FormatLevel: func(value any) string {
			switch fmt.Sprint(value) {
			case zerolog.LevelTraceValue:
				return "Trace:"
			case zerolog.LevelDebugValue:
				return "Debug:"
			case zerolog.LevelWarnValue:
				return "Warning:"
			case zerolog.LevelErrorValue, zerolog.LevelFatalValue, zerolog.LevelPanicValue:
				return "Error:"
			default:
				return ""
			}
		},
	})
}
