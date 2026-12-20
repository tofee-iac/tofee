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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/utils"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/contrib/workflowstreams"
)

type Activities struct {
	tf     *tofu.Tofu
	tmpDir string
}

func (a *Activities) startHeartbeat(ctx context.Context) func() {
	info := activity.GetInfo(ctx)

	heartbeatCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	heartbeatInterval := 30 * time.Second
	if timeout := info.HeartbeatTimeout; timeout > 0 {
		heartbeatInterval = min(heartbeatInterval, max(timeout/2, time.Nanosecond))
	}

	activity.RecordHeartbeat(ctx)

	go func() {
		defer close(done)

		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()

		for {
			select {
			case <-heartbeatCtx.Done():
				return

			case <-ticker.C:
				activity.RecordHeartbeat(ctx)
			}
		}
	}()

	return func() {
		cancel()
		<-done
	}
}

type commandOutput struct {
	Stdout io.Writer
	Stderr io.Writer

	stdoutText bytes.Buffer
	stderrText bytes.Buffer
	stdoutLog  *utils.LineWriter
	stderrLog  *utils.LineWriter

	closeStream func()
}

func (o *commandOutput) Flush() {
	o.stdoutLog.Flush()
	o.stderrLog.Flush()
	o.closeStream()
}

func NewActivities(backendAddress, tmpDir string) (*Activities, error) {
	tofeeTmpDir, err := filepath.Abs(filepath.Join(tmpDir, "tofee")) // Cache dir for cloning data
	if err != nil {
		return nil, fmt.Errorf("resolve temporary directory: %w", err)
	}

	providerCacheDir := filepath.Join(tofeeTmpDir, "providers") // Cache dir for providers

	log.Info().Str("path", providerCacheDir).Msg("Preparing shared temporary directory and provider cache")
	if err := os.MkdirAll(providerCacheDir, 0o755); err != nil {
		log.Error().Err(err).Msg("Error creating tmp directory")
		return nil, err
	}

	tf, err := tofu.New(backendAddress, providerCacheDir)
	if err != nil {
		return nil, fmt.Errorf("error create tofu instance: %w", err)
	}

	return &Activities{
		tf:     tf,
		tmpDir: tofeeTmpDir,
	}, nil
}

func newCommandOutput(ctx context.Context, workflowID, updateID, stage string) *commandOutput {
	logger := activity.GetLogger(ctx)
	info := activity.GetInfo(ctx)

	stream := workflowstreams.NewClient(
		activity.GetClient(ctx),
		workflowID,
		workflowstreams.Options{
			BatchInterval:    250 * time.Millisecond,
			MaxBatchSize:     50,
			MaxRetryDuration: 5 * time.Second,
		},
	)

	topic := stream.Topic(tofu.StreamTopic(updateID))

	output := &commandOutput{
		stdoutLog: &utils.LineWriter{
			LogLine: func(line string) {
				publishStream(topic, &info, stage, "stdout", line)
			},
		},
		stderrLog: &utils.LineWriter{
			LogLine: func(line string) {
				publishStream(topic, &info, stage, "stderr", line)
			},
		},
		closeStream: func() {
			closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()

			if err := stream.Close(closeCtx); err != nil {
				logger.Warn("Error flushing command stream", "error", err)
			}
		},
	}

	output.Stdout = io.MultiWriter(&output.stdoutText, output.stdoutLog)
	output.Stderr = io.MultiWriter(&output.stderrText, output.stderrLog)

	return output
}

func publishStream(topic *workflowstreams.TopicHandle, info *activity.Info, stage, source, line string) {
	event := tofu.StreamEvent{
		Stage:      stage,
		Stream:     source,
		ActivityID: info.ActivityID,
		Attempt:    info.Attempt,
	}

	var header struct {
		Type string `json:"type"`
	}

	if err := json.Unmarshal([]byte(line), &header); err == nil && header.Type != "" {
		event.Event = json.RawMessage(line)
	} else {
		event.Text = line
	}

	topic.Publish(event, false)
}
