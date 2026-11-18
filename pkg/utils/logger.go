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

package utils

import (
	"bytes"
	"strings"
)

type LineWriter struct {
	buffer  bytes.Buffer
	LogLine func(string)
}

func (w *LineWriter) Write(p []byte) (int, error) {
	w.buffer.Write(p)

	for {
		index := bytes.IndexByte(w.buffer.Bytes(), '\n')
		if index < 0 {
			break
		}

		line := w.buffer.Next(index + 1)
		w.LogLine(strings.TrimRight(string(line), "\r\n"))
	}

	return len(p), nil
}

func (w *LineWriter) Flush() {
	if w.buffer.Len() > 0 {
		w.LogLine(w.buffer.String())
		w.buffer.Reset()
	}
}
