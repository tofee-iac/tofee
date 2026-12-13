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
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofee"
	temporal "github.com/zigflow/helpers"
	"github.com/zigflow/zigflow/pkg/codec"
	"go.temporal.io/sdk/client"
)

const (
	KeyCodecEndpoint        = "codec-endpoint"
	KeyCodecHeaders         = "codec-headers"
	KeyConvertData          = "convert-data"
	KeyConverterFailureData = "convert-failure-data"
	KeyConverterKeyPath     = "converter-key-path"
)

func parseDataConverter(cmd *cobra.Command) ([]temporal.Option, error) {
	convertEndpoint, err := cmd.Flags().GetString(KeyCodecEndpoint)
	if err != nil {
		return nil, err
	}
	codecHeaders, err := cmd.Flags().GetStringToString(KeyCodecHeaders)
	if err != nil {
		return nil, err
	}
	convertData, err := cmd.Flags().GetString(KeyConvertData)
	if err != nil {
		return nil, err
	}
	converterFailureData, err := cmd.Flags().GetBool(KeyConverterFailureData)
	if err != nil {
		return nil, err
	}
	converterKeyPath, err := cmd.Flags().GetString(KeyConverterKeyPath)
	if err != nil {
		return nil, err
	}

	codecType, err := codec.ParseCodecType(convertData)
	if err != nil {
		return nil, err
	}
	dataConverter, err := codec.NewDataConverter(codecType, convertEndpoint, converterKeyPath, codecHeaders)
	if err != nil {
		return nil, err
	}

	return []temporal.Option{
		temporal.WithDataConverter(dataConverter),
		func(o *client.Options) error {
			if converterFailureData {
				return temporal.WithFailureConverter(dataConverter)(o)
			}
			return nil
		},
	}, nil
}

// NewConnection creates a new Temporal client connection common to all Tofee commands
func NewConnection(cmd *cobra.Command, temporalOpts *temporal.TemporalOpts, opts ...temporal.Option) (client.Client, error) {
	dataConverter, err := parseDataConverter(cmd)
	if err != nil {
		return nil, err
	}

	options := append(
		temporal.ParseCobraOpts(temporalOpts),
		temporal.WithZerolog(&log.Logger),
	)
	options = append(options, dataConverter...)

	// Add any additional options passed in - this should be used sparingly
	options = append(options, opts...)

	log.Debug().Str("namespace", temporalOpts.Namespace).Msg("Creating Temporal client connection")
	c, err := temporal.NewConnection(options...)
	if err != nil {
		log.Error().Err(err).Str("namespace", temporalOpts.Namespace).Msg("Unable to connect to Temporal")
		return nil, gh.FatalError{
			Cause: err,
			Msg:   tofee.ErrUnableToCreateClient,
		}
	}

	log.Debug().Msg("Temporal client connection created")
	return c, nil
}
