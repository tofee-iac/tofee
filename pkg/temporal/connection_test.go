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
	"strconv"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/client"
)

func connectionFlags(t *testing.T) *cobra.Command {
	t.Helper()
	command := &cobra.Command{}
	command.SetContext(t.Context())
	for _, key := range []string{
		KeyCodecEndpoint, KeyConvertData, KeyConverterKeyPath, KeyExternalStorage, KeyExternalStorageS3Bucket,
		KeyExternalStorageS3Region, KeyExternalStorageS3DriverName, KeyExternalStorageS3Endpoint, KeyExternalStorageS3AccessKeyID,
		KeyExternalStorageS3SecretAccessKey, KeyExternalStorageS3SessionToken,
	} {
		command.Flags().String(key, "", "")
	}
	command.Flags().StringToString(KeyCodecHeaders, nil, "")
	command.Flags().Bool(KeyConverterFailureData, false, "")
	command.Flags().Bool(KeyExternalStorageS3UsePathStyle, false, "")
	command.Flags().Int(KeyExternalStoragePayloadSizeThreshold, 0, "")
	command.Flags().Int(KeyExternalStorageS3MaxPayloadSize, 0, "")
	return command
}

func TestConnectionDataConverterOptions(t *testing.T) {
	for _, tt := range []struct {
		name, codec       string
		failures, invalid bool
	}{
		{name: "default"}, {name: "failure conversion", failures: true}, {name: "unknown codec", codec: "unsupported", invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := connectionFlags(t)
			require.NoError(t, command.Flags().Set(KeyConvertData, tt.codec))
			require.NoError(t, command.Flags().Set(KeyConverterFailureData, strconv.FormatBool(tt.failures)))
			options, err := parseDataConverter(command)
			if tt.invalid {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			var settings client.Options
			for _, option := range options {
				require.NoError(t, option(&settings))
			}
			if tt.failures {
				assert.NotNil(t, settings.FailureConverter)
			} else {
				assert.Nil(t, settings.FailureConverter)
			}
		})
	}
}

func TestExternalStorageOptions(t *testing.T) {
	for _, tt := range []struct {
		name, kind, threshold string
		invalid               bool
	}{
		{"disabled", "", "0", false}, {"invalid threshold", "", "-1", true}, {"unknown driver", "unsupported", "0", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := connectionFlags(t)
			require.NoError(t, command.Flags().Set(KeyExternalStorage, tt.kind))
			require.NoError(t, command.Flags().Set(KeyExternalStoragePayloadSizeThreshold, tt.threshold))
			option, err := parseExternalStorage(command)
			if tt.invalid {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, option)
			}
		})
	}
}
