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

package utils

import (
	"context"
	"errors"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/contrib/workflowstreams"
)

const (
	CLOSE_STREAM  = "close"
	STDERR_STREAM = "stderr"
	STDOUT_STREAM = "stdout"
)

type StreamLogger struct {
	Stderr *LineWriter
	Stdout *LineWriter

	sc *workflowstreams.Client
}

func (s *StreamLogger) Close(ctx context.Context) error {
	var err error

	s.Stderr.Flush()
	s.Stdout.Flush()

	err = errors.Join(err, s.sc.Flush(ctx))
	err = errors.Join(err, s.sc.Close(ctx))

	return err
}

// NewStreamLogger creates a StreamLogger instance which sends data to activity logger and Temporal Workflow Streams
func NewStreamLogger(ctx context.Context) (*StreamLogger, error) {
	logger := activity.GetLogger(ctx)

	s := &StreamLogger{}

	sc, err := workflowstreams.NewClientFromActivity(ctx, workflowstreams.Options{})
	if err != nil {
		return nil, err
	}
	s.sc = sc

	stdoutStream := sc.Topic(STDOUT_STREAM)
	stderrStream := sc.Topic(STDERR_STREAM)

	s.Stdout = &LineWriter{
		LogLine: func(line []byte) {
			logger.Debug("Stdout data received", "output", string(line))
			stdoutStream.Publish(line, false)
		},
	}
	s.Stderr = &LineWriter{
		LogLine: func(line []byte) {
			logger.Debug("Stderr data received", "output", string(line))
			stderrStream.Publish(line, false)
		},
	}

	return s, nil
}
