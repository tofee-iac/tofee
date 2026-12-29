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
	"fmt"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/tofee-iac/tofee/pkg/tofee"
	temporal "github.com/zigflow/helpers"
	"github.com/zigflow/helpers/externalstorage"
	"github.com/zigflow/zigflow/pkg/codec"
	"go.temporal.io/sdk/client"
)

const (
	KeyCodecEndpoint        = "codec-endpoint"
	KeyCodecHeaders         = "codec-headers"
	KeyConvertData          = "convert-data"
	KeyConverterFailureData = "convert-failure-data"
	KeyConverterKeyPath     = "converter-key-path"

	KeyExternalStorage                     = "external-storage"
	KeyExternalStoragePayloadSizeThreshold = "external-storage-payload-size-threshold"

	KeyExternalStorageS3Bucket          = "external-storage-s3-bucket"
	KeyExternalStorageS3Region          = "external-storage-s3-region"
	KeyExternalStorageS3DriverName      = "external-storage-s3-driver-name"
	KeyExternalStorageS3MaxPayloadSize  = "external-storage-s3-max-payload-size"
	KeyExternalStorageS3Endpoint        = "external-storage-s3-endpoint"
	KeyExternalStorageS3UsePathStyle    = "external-storage-s3-use-path-style"
	KeyExternalStorageS3AccessKeyID     = "external-storage-s3-access-key-id"
	KeyExternalStorageS3SecretAccessKey = "external-storage-s3-secret-access-key"
	KeyExternalStorageS3SessionToken    = "external-storage-s3-session-token"

	KeyExternalStorageGCSBucket           = "external-storage-gcs-bucket"
	KeyExternalStorageGCSDriverName       = "external-storage-gcs-driver-name"
	KeyExternalStorageGCSMaxPayloadSize   = "external-storage-gcs-max-payload-size"
	KeyExternalStorageGCSEndpoint         = "external-storage-gcs-endpoint"
	KeyExternalStorageGCSCredentialsFile  = "external-storage-gcs-credentials-file"
	KeyExternalStorageGCSNoAuthentication = "external-storage-gcs-no-authentication"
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

func parseExternalStorage(cmd *cobra.Command) (temporal.Option, error) {
	rawStorageType, err := cmd.Flags().GetString(KeyExternalStorage)
	if err != nil {
		return nil, err
	}
	if rawStorageType == string(externalstorage.StorageTypeNone) {
		return nil, gh.FatalError{
			Msg: "External storage is required; configure --external-storage and the settings.",
		}
	}

	storageThreshold, err := cmd.Flags().GetInt(KeyExternalStoragePayloadSizeThreshold)
	if err != nil {
		return nil, err
	}
	if storageThreshold < 0 {
		return nil, fmt.Errorf("storage threshold must be greater than or equal to 0")
	}

	storageType, err := externalstorage.ParseStorageType(rawStorageType)
	if err != nil {
		return nil, err
	}

	var config *externalstorage.Config
	switch storageType {
	case externalstorage.StorageTypeS3:
		config, err = parseS3Config(cmd)
	case externalstorage.StorageTypeGCS:
		config, err = parseGCSConfig(cmd)
	default:
		return nil, fmt.Errorf("invalid storage type provided")
	}
	if err != nil {
		return nil, err
	}

	config.PayloadSizeThreshold = storageThreshold

	externalStorage, err := externalstorage.New(cmd.Context(), storageType, config)
	if err != nil {
		return nil, err
	}

	return temporal.WithExternalStorageFactory(*externalStorage), nil
}

func parseGCSConfig(cmd *cobra.Command) (*externalstorage.Config, error) {
	bucket, err := cmd.Flags().GetString(KeyExternalStorageGCSBucket)
	if err != nil {
		return nil, err
	}

	driverName, err := cmd.Flags().GetString(KeyExternalStorageGCSDriverName)
	if err != nil {
		return nil, err
	}

	maxPayloadSize, err := cmd.Flags().GetInt(KeyExternalStorageGCSMaxPayloadSize)
	if err != nil {
		return nil, err
	}

	endpoint, err := cmd.Flags().GetString(KeyExternalStorageGCSEndpoint)
	if err != nil {
		return nil, err
	}

	credentialsFile, err := cmd.Flags().GetString(KeyExternalStorageGCSCredentialsFile)
	if err != nil {
		return nil, err
	}

	noAuthentication, err := cmd.Flags().GetBool(KeyExternalStorageGCSNoAuthentication)
	if err != nil {
		return nil, err
	}

	return &externalstorage.Config{
		GCSConfig: &temporal.GCSConfig{
			Bucket:           bucket,
			DriverName:       driverName,
			MaxPayloadSize:   maxPayloadSize,
			Endpoint:         endpoint,
			CredentialsFile:  credentialsFile,
			NoAuthentication: noAuthentication,
		},
	}, nil
}

func parseS3Config(cmd *cobra.Command) (*externalstorage.Config, error) {
	s3Bucket, err := cmd.Flags().GetString(KeyExternalStorageS3Bucket)
	if err != nil {
		return nil, err
	}
	s3Region, err := cmd.Flags().GetString(KeyExternalStorageS3Region)
	if err != nil {
		return nil, err
	}
	s3DriverName, err := cmd.Flags().GetString(KeyExternalStorageS3DriverName)
	if err != nil {
		return nil, err
	}
	s3MaxPayload, err := cmd.Flags().GetInt(KeyExternalStorageS3MaxPayloadSize)
	if err != nil {
		return nil, err
	}
	s3Endpoint, err := cmd.Flags().GetString(KeyExternalStorageS3Endpoint)
	if err != nil {
		return nil, err
	}
	s3UsePathStyle, err := cmd.Flags().GetBool(KeyExternalStorageS3UsePathStyle)
	if err != nil {
		return nil, err
	}
	s3AccessKeyID, err := cmd.Flags().GetString(KeyExternalStorageS3AccessKeyID)
	if err != nil {
		return nil, err
	}
	s3SecretAccessKey, err := cmd.Flags().GetString(KeyExternalStorageS3SecretAccessKey)
	if err != nil {
		return nil, err
	}
	s3SessionToken, err := cmd.Flags().GetString(KeyExternalStorageS3SessionToken)
	if err != nil {
		return nil, err
	}

	return &externalstorage.Config{
		S3Config: &temporal.S3Config{
			Bucket:          s3Bucket,
			Region:          s3Region,
			DriverName:      s3DriverName,
			MaxPayloadSize:  s3MaxPayload,
			Endpoint:        s3Endpoint,
			AccessKeyID:     s3AccessKeyID,
			SecretAccessKey: s3SecretAccessKey,
			SessionToken:    s3SessionToken,
			UsePathStyle:    s3UsePathStyle,
		},
	}, nil
}

// NewConnection creates a new Temporal client connection common to all Tofee commands
func NewConnection(cmd *cobra.Command, temporalOpts *temporal.TemporalOpts, opts ...temporal.Option) (client.Client, error) {
	dataConverter, err := parseDataConverter(cmd)
	if err != nil {
		return nil, err
	}

	storage, err := parseExternalStorage(cmd)
	if err != nil {
		return nil, err
	}

	options := append(
		temporal.ParseCobraOpts(temporalOpts),
		temporal.WithZerolog(&log.Logger),
		storage,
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
