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
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	temporal "github.com/zigflow/helpers"
	"github.com/zigflow/zigflow/pkg/externalstorage"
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
		{"storage required", "", "0", true},
		{"invalid threshold", string(externalstorage.StorageTypeS3), "-1", true},
		{"unknown driver", "unsupported", "0", true},
		{"S3 default threshold", string(externalstorage.StorageTypeS3), "0", false},
		{"S3 explicit threshold", string(externalstorage.StorageTypeS3), "1024", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := connectionFlags(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodHead, r.Method)
				assert.Equal(t, "/test-bucket", r.URL.Path)
				w.WriteHeader(http.StatusOK)
			}))
			t.Cleanup(server.Close)
			require.NoError(t, command.Flags().Set(KeyExternalStorage, tt.kind))
			require.NoError(t, command.Flags().Set(KeyExternalStoragePayloadSizeThreshold, tt.threshold))
			s3 := &temporal.S3Config{
				Bucket: "test-bucket", Region: "us-east-1", DriverName: "test.s3", MaxPayloadSize: 1024 * 1024,
				Endpoint: server.URL, AccessKeyID: "test-access", SecretAccessKey: "test-secret",
				SessionToken: "test-session", UsePathStyle: true,
			}
			for flag, value := range map[string]string{
				KeyExternalStorageS3Bucket: s3.Bucket, KeyExternalStorageS3Region: s3.Region,
				KeyExternalStorageS3DriverName: s3.DriverName, KeyExternalStorageS3MaxPayloadSize: strconv.Itoa(s3.MaxPayloadSize),
				KeyExternalStorageS3Endpoint: s3.Endpoint, KeyExternalStorageS3AccessKeyID: s3.AccessKeyID,
				KeyExternalStorageS3SecretAccessKey: s3.SecretAccessKey, KeyExternalStorageS3SessionToken: s3.SessionToken,
				KeyExternalStorageS3UsePathStyle: strconv.FormatBool(s3.UsePathStyle),
			} {
				require.NoError(t, command.Flags().Set(flag, value))
			}
			option, err := parseExternalStorage(command)
			if tt.invalid {
				assert.Error(t, err)
				assert.Nil(t, option)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, option)
			config, err := parseS3Config(command)
			require.NoError(t, err)
			assert.Equal(t, s3, config.S3Confg)
			var settings client.Options
			require.NoError(t, option(&settings))
			threshold, err := strconv.Atoi(tt.threshold)
			require.NoError(t, err)
			assert.Equal(t, threshold, settings.ExternalStorage.PayloadSizeThreshold)
			require.Len(t, settings.ExternalStorage.Drivers, 1)
			assert.Equal(t, s3.DriverName, settings.ExternalStorage.Drivers[0].Name())
		})
	}
}
