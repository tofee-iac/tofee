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
	"path/filepath"
	"strconv"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	temporal "github.com/zigflow/helpers"
	"github.com/zigflow/helpers/externalstorage"
	"go.temporal.io/sdk/client"
)

const testStorageBucket = "test-bucket"

func connectionFlags(t *testing.T) *cobra.Command {
	t.Helper()
	command := &cobra.Command{}
	command.SetContext(t.Context())
	for _, key := range []string{
		KeyCodecEndpoint, KeyConvertData, KeyConverterKeyPath, KeyExternalStorage, KeyExternalStorageS3Bucket,
		KeyExternalStorageS3Region, KeyExternalStorageS3DriverName, KeyExternalStorageS3Endpoint, KeyExternalStorageS3AccessKeyID,
		KeyExternalStorageS3SecretAccessKey, KeyExternalStorageS3SessionToken,
		KeyExternalStorageGCSBucket, KeyExternalStorageGCSDriverName, KeyExternalStorageGCSEndpoint,
		KeyExternalStorageGCSCredentialsFile,
	} {
		command.Flags().String(key, "", "")
	}
	command.Flags().StringToString(KeyCodecHeaders, nil, "")
	command.Flags().Bool(KeyConverterFailureData, false, "")
	command.Flags().Bool(KeyExternalStorageS3UsePathStyle, false, "")
	command.Flags().Bool(KeyExternalStorageGCSNoAuthentication, false, "")
	command.Flags().Int(KeyExternalStoragePayloadSizeThreshold, 0, "")
	command.Flags().Int(KeyExternalStorageS3MaxPayloadSize, 0, "")
	command.Flags().Int(KeyExternalStorageGCSMaxPayloadSize, 0, "")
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
				Bucket: testStorageBucket, Region: "us-east-1", DriverName: "test.s3", MaxPayloadSize: 1024 * 1024,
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
			assert.Equal(t, s3, config.S3Config)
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

func TestParseGCSConfig(t *testing.T) {
	for _, tt := range []struct {
		name   string
		config temporal.GCSConfig
	}{
		{name: "defaults"},
		{name: "authenticated GCS", config: temporal.GCSConfig{
			Bucket: testStorageBucket, DriverName: "test.gcs", MaxPayloadSize: 1024 * 1024,
			CredentialsFile: "credentials.json",
		}},
		{name: "emulator", config: temporal.GCSConfig{
			Bucket: testStorageBucket, Endpoint: "http://localhost:4443", NoAuthentication: true,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := connectionFlags(t)
			for flag, value := range map[string]string{
				KeyExternalStorageGCSBucket:           tt.config.Bucket,
				KeyExternalStorageGCSDriverName:       tt.config.DriverName,
				KeyExternalStorageGCSMaxPayloadSize:   strconv.Itoa(tt.config.MaxPayloadSize),
				KeyExternalStorageGCSEndpoint:         tt.config.Endpoint,
				KeyExternalStorageGCSCredentialsFile:  tt.config.CredentialsFile,
				KeyExternalStorageGCSNoAuthentication: strconv.FormatBool(tt.config.NoAuthentication),
			} {
				require.NoError(t, command.Flags().Set(flag, value))
			}

			config, err := parseGCSConfig(command)
			require.NoError(t, err)
			assert.Equal(t, &tt.config, config.GCSConfig)
			assert.Nil(t, config.S3Config)
		})
	}
}

func TestGCSExternalStorageOptions(t *testing.T) {
	// Emulator configuration must work without consulting the machine's credentials.
	t.Setenv("STORAGE_EMULATOR_HOST", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", filepath.Join(t.TempDir(), "missing.json"))
	for _, tt := range []struct {
		name       string
		threshold  int
		driverName string
		status     int
		wantError  string
	}{
		{name: "default settings", status: http.StatusOK},
		{name: "custom settings", threshold: 1024, driverName: "test.gcs", status: http.StatusOK},
		{name: "missing bucket", status: http.StatusNotFound, wantError: "validate external storage bucket"},
		{name: "access denied", status: http.StatusForbidden, wantError: "validate external storage bucket"},
		{name: "negative threshold", threshold: -1, wantError: "storage threshold must be greater than or equal to 0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/storage/v1/b/test-bucket", r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				if tt.status == http.StatusOK {
					_, err := w.Write([]byte(`{"kind":"storage#bucket","name":"test-bucket"}`))
					assert.NoError(t, err)
				}
			}))
			t.Cleanup(server.Close)
			command := connectionFlags(t)
			for flag, value := range map[string]string{
				KeyExternalStorage:                     string(externalstorage.StorageTypeGCS),
				KeyExternalStoragePayloadSizeThreshold: strconv.Itoa(tt.threshold),
				KeyExternalStorageGCSBucket:            "test-bucket",
				KeyExternalStorageGCSEndpoint:          server.URL,
				KeyExternalStorageGCSNoAuthentication:  "true",
				KeyExternalStorageGCSDriverName:        tt.driverName,
			} {
				require.NoError(t, command.Flags().Set(flag, value))
			}
			option, err := parseExternalStorage(command)
			if tt.threshold < 0 {
				require.ErrorContains(t, err, tt.wantError)
				assert.Nil(t, option)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, option)
			var settings client.Options
			err = option(&settings)
			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, settings.ExternalStorage)
			assert.Equal(t, tt.threshold, settings.ExternalStorage.PayloadSizeThreshold)
			require.Len(t, settings.ExternalStorage.Drivers, 1)
			wantName := tt.driverName
			if wantName == "" {
				wantName = "gcp.gcsdriver"
			}
			assert.Equal(t, wantName, settings.ExternalStorage.Drivers[0].Name())
		})
	}
}
