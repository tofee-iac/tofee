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

package logging

import (
	"context"
	"errors"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/tofee-iac/tofee/pkg/utils"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/contrib/workflowstreams"
	"go.temporal.io/sdk/converter"
)

const (
	ErrConvertingStreamPayload = "Error converting stream payload"
)

func NewStreams(ctx context.Context, stream *workflowstreams.Client, dc converter.DataConverter, handlerID string) error {
	fromOffset, err := stream.GetOffset(ctx)
	if err != nil {
		if _, ok := errors.AsType[*serviceerror.NotFound](err); !ok {
			return err
		}
		fromOffset = 0 // First apply: the workflow does not exist yet.
	}

readLogs:
	for item, err := range stream.Subscribe(ctx, workflowstreams.SubscribeOptions{
		FromOffset: fromOffset,
		Topics: []string{
			utils.CLOSE_STREAM,
			utils.STDOUT_STREAM,
			utils.STDERR_STREAM,
		},
	}) {
		if err != nil {
			return err
		}

		switch item.Topic {
		case utils.CLOSE_STREAM:
			var updateID string
			if err := dc.FromPayload(item.Data, &updateID); err != nil {
				return gh.FatalError{
					Cause: err,
					WithParams: func(l *zerolog.Event) *zerolog.Event {
						return l.Str("stream", utils.CLOSE_STREAM)
					},
					Msg: ErrConvertingStreamPayload,
				}
			}
			if updateID == handlerID {
				log.Trace().
					Str("updateId", updateID).
					Str("handlerId", handlerID).
					Msg("Stream closing")
				break readLogs
			}
			continue

		case utils.STDOUT_STREAM, utils.STDERR_STREAM:
			var evt []byte
			if err := dc.FromPayload(item.Data, &evt); err != nil {
				return gh.FatalError{
					Cause: err,
					WithParams: func(l *zerolog.Event) *zerolog.Event {
						return l.Str("stream", item.Topic)
					},
					Msg: ErrConvertingStreamPayload,
				}
			}

			log.Info().
				Str("streamType", item.Topic).
				Bytes("line", evt).
				Msg("Stream data")
		}
	}

	return nil
}
