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

package temporal

import (
	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/tofee-iac/tofee/pkg/tofee"
	temporal "github.com/zigflow/helpers"
	"go.temporal.io/sdk/client"
)

// NewConnection creates a new Temporal client connection common to all Tofee commands
func NewConnection(temporalOpts *temporal.TemporalOpts, opts ...temporal.Option) (client.Client, error) {
	options := append(
		temporal.ParseCobraOpts(temporalOpts),
		temporal.WithZerolog(&log.Logger),
	)

	// Add any additional options passed in - this should be used sparingly
	options = append(options, opts...)

	log.Debug().Msg("Creating Temporal client connection")
	c, err := temporal.NewConnection(options...)
	if err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   tofee.ErrUnableToCreateClient,
		}
	}

	log.Debug().Msg("Temporal client connection created")
	return c, nil
}
