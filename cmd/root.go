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

package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"uuid"

	gh "github.com/mrsimonemms/golang-helpers"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tofee-iac/tofee/cmd/workspace"
	tmprl "github.com/tofee-iac/tofee/pkg/temporal"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"github.com/tofee-iac/tofee/pkg/workflows"
	temporal "github.com/zigflow/helpers"
	"github.com/zigflow/helpers/externalstorage"
	"github.com/zigflow/zigflow/pkg/codec"
	"gopkg.in/natefinch/lumberjack.v2"
)

var logFilePath string

type commonOpts struct {
	workflows.CommonInput

	FilePath  string `json:"filePath"`
	Input     bool
	Output    string
	Variables tofu.VariableInputs
}

type rootOpts struct {
	CodecEndpoint      string
	CodecHeaders       map[string]string
	ConvertData        string
	ConvertFailureData bool
	ConvertKeyPath     string
	DataDir            string
	LogLevel           string
	NoColor            bool

	ExternalStorage                     string
	ExternalStoragePayloadSizeThreshold int

	ExternalStorageS3Bucket          string
	ExternalStorageS3Region          string
	ExternalStorageS3DriverName      string
	ExternalStorageS3MaxPayloadSize  int
	ExternalStorageS3Endpoint        string
	ExternalStorageS3AccessKeyID     string
	ExternalStorageS3SecretAccessKey string
	ExternalStorageS3SessionToken    string
	ExternalStorageS3UsePathStyle    bool

	ExternalStorageGCSBucket           string
	ExternalStorageGCSDriverName       string
	ExternalStorageGCSMaxPayloadSize   int
	ExternalStorageGCSEndpoint         string
	ExternalStorageGCSCredentialsFile  string
	ExternalStorageGCSNoAuthentication bool

	temporalOpts *temporal.TemporalOpts
}

func (c *commonOpts) addFlags(cmd *cobra.Command) {
	viper.SetDefault("file_path", ".")
	cmd.Flags().StringVarP(
		&c.FilePath, "file-path", "f",
		viper.GetString("file_path"), "Path to Terraform files",
	)

	c.addExecutionFlags(cmd)
}

func (c *commonOpts) addExecutionFlags(cmd *cobra.Command) {
	viper.SetDefault("heartbeat_timeout", workflows.DefaultHeartbeatTimeout)
	cmd.Flags().DurationVar(
		&c.HeartbeatTimeout, "heartbeat-timeout",
		viper.GetDuration("heartbeat_timeout"),
		"Maximum time without an Activity heartbeat; zero uses the default",
	)

	cmd.Flags().DurationVar(
		&c.LockTimeout, "lock-timeout",
		viper.GetDuration("lock_timeout"), "Maximum time to wait to acquire the state lock; zero disables waiting",
	)

	viper.SetDefault("max_attempts", workflows.DefaultMaxAttempts)
	cmd.Flags().Int32Var(
		&c.MaxAttempts, "max-attempts",
		viper.GetInt32("max_attempts"), "Maximum attempts including the initial attempt; 1 disables retries",
	)

	viper.SetDefault("output", tofu.OutputTable)
	cmd.Flags().StringVarP(
		&c.Output, "output", "o",
		viper.GetString("output"), fmt.Sprintf(
			"Output format: %s, %s, %s",
			tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML,
		),
	)

	viper.SetDefault("retry_backoff", workflows.DefaultRetryBackoff)
	cmd.Flags().Float64Var(
		&c.RetryBackoff, "retry-backoff",
		viper.GetFloat64("retry_backoff"), "Retry delay multiplier; must be at least 1",
	)

	viper.SetDefault("retry_interval", workflows.DefaultRetryInterval)
	cmd.Flags().DurationVar(
		&c.RetryInterval, "retry-interval",
		viper.GetDuration("retry_interval"), "Initial delay before retrying a failed execution",
	)

	viper.SetDefault("retry_max_interval", workflows.DefaultRetryMaxInterval)
	cmd.Flags().DurationVar(
		&c.RetryMaxInterval, "retry-max-interval",
		viper.GetDuration("retry_max_interval"), "Maximum delay between execution attempts",
	)

	viper.SetDefault("timeout", workflows.DefaultActivityTimeout)
	cmd.Flags().DurationVar(
		&c.Timeout, "timeout",
		viper.GetDuration("timeout"), "Maximum duration of each execution attempt, for example 30m or 2h",
	)
}

type variableFlag struct {
	inputs *tofu.VariableInputs
	file   bool
}

func (f *variableFlag) String() string {
	return ""
}

func (f *variableFlag) Type() string {
	return "string"
}

func (f *variableFlag) Set(value string) error {
	input := tofu.VariableInput{Value: value}

	if f.file {
		contents, err := os.ReadFile(value)
		if err != nil {
			return fmt.Errorf("read variable file %q: %w", value, err)
		}

		input = tofu.VariableInput{
			FileName: filepath.Base(value),
			Contents: contents,
		}
	} else {
		name, _, found := strings.Cut(value, "=")
		if !found || strings.TrimSpace(name) == "" {
			return fmt.Errorf("variable must use name=value syntax")
		}
	}

	*f.inputs = append(*f.inputs, input)

	return nil
}

func (c *commonOpts) addVariableFlags(cmd *cobra.Command) {
	viper.SetDefault("input", true)
	cmd.Flags().BoolVar(
		&c.Input, "input",
		viper.GetBool("input"), "Prompt for missing required variables when running interactively",
	)

	cmd.Flags().Var(
		&variableFlag{inputs: &c.Variables},
		strings.TrimPrefix(tofu.FlagVar, "-"),
		"Set an input variable as name=value; may be repeated",
	)

	cmd.Flags().Var(
		&variableFlag{inputs: &c.Variables, file: true},
		strings.TrimPrefix(tofu.FlagVarFile, "-"),
		"Load a local HCL or JSON variable file; may be repeated",
	)
}

func (c *commonOpts) prepareFilePath(cmd *cobra.Command, args []string) error {
	snapshotFlag := ""
	for _, name := range []string{"destroy", "refresh-only"} {
		if cmd.Flags().Lookup(name) == nil {
			continue
		}

		enabled, err := cmd.Flags().GetBool(name)
		if err != nil {
			return err
		}
		if enabled {
			snapshotFlag = name
			break
		}
	}

	refreshStalePlan := false
	if cmd.Flags().Lookup("refresh-stale-plan") != nil {
		var err error
		refreshStalePlan, err = cmd.Flags().GetBool("refresh-stale-plan")
		if err != nil {
			return err
		}
	}

	ignoreFilePath := snapshotFlag != "" || (len(args) > 0 && !refreshStalePlan)

	if ignoreFilePath {
		if cmd.Flags().Changed("file-path") {
			message := "--file-path is ignored when applying a saved plan; using the plan's configuration snapshot."
			if snapshotFlag != "" {
				message = fmt.Sprintf(
					"--file-path is ignored with --%s; using the workspace's stored configuration snapshot.",
					snapshotFlag,
				)
			}

			log.Warn().Msg(message)

			if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %s\n", message); err != nil {
				return fmt.Errorf("write file-path warning: %w", err)
			}
		}

		c.FilePath = ""
	} else if cmd.Flags().Lookup("file-path") != nil {
		f, err := checkFilePathValid(c.FilePath)
		if err != nil {
			return err
		}

		c.FilePath = *f
	}

	return nil
}

func (c *commonOpts) preRunE(cmd *cobra.Command, args []string) error {
	if len(args) > 0 &&
		(cmd.Flags().Changed("var") || cmd.Flags().Changed("var-file")) {
		return fmt.Errorf("variables cannot be supplied when applying a saved plan")
	}

	if err := c.prepareFilePath(cmd, args); err != nil {
		return err
	}

	if !slices.Contains(tofu.OutputTypes, tofu.UIOutput(c.Output)) {
		return fmt.Errorf(
			"invalid output format %q: expected %s, %s or %s",
			c.Output, tofu.OutputTable, tofu.OutputJSON, tofu.OutputYAML,
		)
	}

	if c.Timeout <= 0 {
		return fmt.Errorf("timeout must be greater than zero")
	}

	if c.MaxAttempts <= 0 {
		return fmt.Errorf("max-attempts must be greater than zero")
	}

	if c.RetryInterval <= 0 {
		return fmt.Errorf("retry-interval must be greater than zero")
	}

	if c.RetryMaxInterval <= 0 {
		return fmt.Errorf("retry-max-interval must be greater than zero")
	}

	if c.RetryBackoff < 1 {
		return fmt.Errorf("retry-backoff must be greater than or equal to one")
	}

	if err := c.ValidateOptions(); err != nil {
		return err
	}

	if c.FilePath != "" {
		log.Info().Str("filePath", c.FilePath).
			Msg("Creating client configuration snapshot")

		snapshot, err := tofee.CreateClientSnapshot(cmd.Context(), c.FilePath)
		if err != nil {
			return gh.FatalError{
				Cause: err,
				Msg:   "Unable to snapshot configuration",
			}
		}

		c.Snapshot = snapshot

		log.Info().Int("snapshotBytes", len(snapshot)).
			Msg("Client configuration snapshot created")
	}

	return nil
}

func (c *commonOpts) renderResult(cmd *cobra.Command, result *tofu.UIResult, operationErr error) error {
	result.Status = tofu.StatusSucceeded

	if operationErr != nil {
		log.Error().Err(operationErr).Str("operation", result.Operation).Str("planId", result.PlanID).Msg("Operation failed")
		result.Status = tofu.StatusFailed
		result.Error = tofee.OperationUIError(operationErr)

		events, err := tofee.OperationFailureEvents(operationErr)
		if err != nil {
			log.Warn().Err(err).Msg("Unable to recover failed operation events")
		} else if events != nil {
			result.Events = events
		}
	}

	if err := renderUIResult(cmd, result, cmd.OutOrStdout(), tofu.UIOutput(c.Output)); err != nil {
		log.Error().Err(err).Str("format", c.Output).Msg("Unable to render operation result")
		return err
	}

	if result.Error == nil {
		log.Info().
			Str("operation", result.Operation).
			Str("planId", result.PlanID).
			Int("eventCount", len(result.Events)).
			Msg("Operation completed")
	}
	if result.Error != nil {
		return gh.FatalError{Msg: result.Error.Message}
	}

	return nil
}

func (c *commonOpts) workflowInput() workflows.CommonInput {
	return c.CommonInput
}

func addRootFlags(rootCmd *cobra.Command, opts *rootOpts) {
	registerExternalStorageFlags(rootCmd, opts)

	rootCmd.PersistentFlags().BoolVar(
		&opts.NoColor, "no-color",
		viper.GetBool("no_color"), "Disable colour in human-readable output",
	)

	rootCmd.PersistentFlags().StringVar(
		&opts.CodecEndpoint, tmprl.KeyCodecEndpoint,
		viper.GetString("codec_endpoint"), "Remote codec server endpoint",
	)

	rootCmd.PersistentFlags().StringToStringVar(
		&opts.CodecHeaders, tmprl.KeyCodecHeaders,
		viper.GetStringMapString("codec_headers"), "Remote codec server headers",
	)
	gh.HideCommandOutput(rootCmd, tmprl.KeyCodecHeaders)

	rootCmd.PersistentFlags().StringVar(
		&opts.ConvertData, tmprl.KeyConvertData,
		viper.GetString("convert_data"), fmt.Sprintf("Data conversion mode: %q, %q, or %q", codec.CodecNone, codec.CodecAES, codec.CodecRemote),
	)

	viper.SetDefault("convert_failure_data", true)
	rootCmd.PersistentFlags().BoolVar(
		&opts.ConvertFailureData, tmprl.KeyConverterFailureData,
		viper.GetBool("convert_failure_data"), "Convert failure payloads as well as workflow data (disable for readable UI errors)",
	)

	viper.SetDefault("converter_key_path", "keys.yaml")
	rootCmd.PersistentFlags().StringVar(
		&opts.ConvertKeyPath, tmprl.KeyConverterKeyPath,
		viper.GetString("converter_key_path"), "Path to conversion keys to encrypt Temporal data with AES",
	)

	viper.SetDefault("log_level", zerolog.InfoLevel.String())
	rootCmd.PersistentFlags().StringVarP(
		&opts.LogLevel, "log-level", "l",
		viper.GetString("log_level"), "Set log level",
	)

	viper.SetDefault("tf_data_dir", ".tofee")
	rootCmd.PersistentFlags().StringVar(
		&opts.DataDir, "data-dir",
		viper.GetString("tf_data_dir"), "Directory for local Tofee data",
	)
}

func checkFilePathValid(filePath string) (*string, error) {
	if filePath == "" {
		return nil, gh.FatalError{
			Msg: "File path is required",
		}
	}

	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return nil, gh.FatalError{
			Cause: err,
			Msg:   "Error resolving file path",
		}
	}

	return new(absPath), nil
}

func getWorkspaceName() (string, error) {
	workspaceName, err := tofee.GetWorkspaceName()
	if err != nil {
		return "", gh.FatalError{
			Cause: err,
			Msg:   "Unable to determine workspace name",
		}
	}

	return workspaceName, nil
}

func newRootCmd() (cmd *cobra.Command, closeLogger func() error) {
	viper.AutomaticEnv()

	var opts rootOpts

	var workerCommand *cobra.Command

	logWriterClose := func() error { return nil }

	rootCmd := &cobra.Command{
		Use:           "tofee",
		Short:         "Durable infrastructure as code",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd != workerCommand {
				f, err := tofee.GetLogPath()
				if err != nil {
					return gh.FatalError{
						Cause: err,
						Msg:   "Unable to determine log file path",
					}
				}

				writer := &lumberjack.Logger{
					Filename:   f,
					MaxSize:    10, // MB
					MaxBackups: 3,
					MaxAge:     7, // Days
					Compress:   true,
				}
				logWriterClose = writer.Close
				logFilePath = writer.Filename

				log.Logger = zerolog.New(writer).With().Timestamp().
					Str("command", cmd.CommandPath()).
					Str("commandId", uuid.New().String()).Logger()
			}

			level, err := zerolog.ParseLevel(opts.LogLevel)
			if err != nil {
				return err
			}
			zerolog.SetGlobalLevel(level)
			log.Info().Str("dataDir", opts.DataDir).Str("logLevel", opts.LogLevel).
				Str("namespace", opts.temporalOpts.Namespace).Msg("Command started")

			if _, err := codec.ParseCodecType(opts.ConvertData); err != nil {
				return err
			}

			if _, err := externalstorage.ParseStorageType(opts.ExternalStorage); err != nil {
				return err
			}

			if cmd != workerCommand {
				if err := tofee.SetTofeePath(opts.DataDir); err != nil {
					return gh.FatalError{
						Cause: err,
						Msg:   "Unable to set tofee directory",
					}
				}

				if err := tofee.EnsureTofeeDir(); err != nil {
					return gh.FatalError{
						Cause: err,
						Msg:   "Unable to ensure tofee directory exists",
					}
				}
			}

			return nil
		},
	}

	addRootFlags(rootCmd, &opts)

	opts.temporalOpts = temporal.NewCobraOpts(rootCmd, &temporal.TemporalOpts{}, &temporal.CobraOpts{
		Persistent: true,
	})

	workerCommand = newWorkerCmd(opts.temporalOpts)
	registerCommands(rootCmd, workerCommand, &opts)

	return rootCmd, func() error {
		return logWriterClose()
	}
}

func registerCommands(rootCmd, workerCmd *cobra.Command, opts *rootOpts) {
	rootCmd.AddCommand(
		newApplyCmd(opts.temporalOpts),
		newDestroyCmd(opts.temporalOpts),
		newGenerateDocsCmd(),
		newImportCmd(opts.temporalOpts),
		newOutputCmd(opts.temporalOpts),
		newPlanCmd(opts.temporalOpts),
		newRefreshCmd(),
		newShowCmd(opts.temporalOpts),
		newStateCmd(opts.temporalOpts),
		newTaintCmd(),
		newUntaintCmd(opts.temporalOpts),
		workerCmd,
		newVersionCmd(),
		workspace.New(opts.temporalOpts),
	)
}

func registerExternalStorageFlags(cmd *cobra.Command, opts *rootOpts) {
	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorage, tmprl.KeyExternalStorage,
		viper.GetString("external_storage"), "External storage type",
	)

	cmd.PersistentFlags().IntVar(
		&opts.ExternalStoragePayloadSizeThreshold, tmprl.KeyExternalStoragePayloadSizeThreshold,
		viper.GetInt("external_storage_payload_size_threshold"), "Configure size threshold to send to external storage. Defaults to 256KB",
	)

	registerS3ExternalStorageFlags(cmd, opts)
	registerGCSExternalStorageFlags(cmd, opts)
}

func registerS3ExternalStorageFlags(cmd *cobra.Command, opts *rootOpts) {
	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageS3Bucket, tmprl.KeyExternalStorageS3Bucket,
		viper.GetString("external_storage_s3_bucket"), "Name of the bucket if using external storage with S3",
	)

	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageS3Region, tmprl.KeyExternalStorageS3Region,
		viper.GetString("external_storage_s3_region"), "Region if using external storage with S3",
	)

	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageS3DriverName, tmprl.KeyExternalStorageS3DriverName,
		viper.GetString("external_storage_s3_driver_name"), "Driver name if using external storage with S3",
	)

	cmd.PersistentFlags().IntVar(
		&opts.ExternalStorageS3MaxPayloadSize, tmprl.KeyExternalStorageS3MaxPayloadSize,
		viper.GetInt("external_storage_s3_max_payload_size"), "Maximum payload size if using external storage with S3",
	)

	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageS3Endpoint, tmprl.KeyExternalStorageS3Endpoint,
		viper.GetString("external_storage_s3_endpoint"), "Endpoint if using external storage with S3",
	)

	cmd.PersistentFlags().BoolVar(
		&opts.ExternalStorageS3UsePathStyle, tmprl.KeyExternalStorageS3UsePathStyle,
		viper.GetBool("external_storage_s3_use_path_style"), "Use path style if using external storage with S3",
	)

	// Also support the idiomatic AWS key for access credentials
	accessKeyID := "external_storage_s3_access_key_id"
	_ = viper.BindEnv(accessKeyID, strings.ToUpper(accessKeyID), "AWS_ACCESS_KEY_ID")
	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageS3AccessKeyID, tmprl.KeyExternalStorageS3AccessKeyID,
		viper.GetString(accessKeyID), "Access key ID if using external storage with S3",
	)
	gh.HideCommandOutput(cmd, tmprl.KeyExternalStorageS3AccessKeyID)

	secretAccessKey := "external_storage_s3_secret_access_key"
	_ = viper.BindEnv(secretAccessKey, strings.ToUpper(secretAccessKey), "AWS_SECRET_ACCESS_KEY")
	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageS3SecretAccessKey, tmprl.KeyExternalStorageS3SecretAccessKey,
		viper.GetString(secretAccessKey), "Secret access key if using external storage with S3",
	)
	gh.HideCommandOutput(cmd, tmprl.KeyExternalStorageS3SecretAccessKey)

	sessionToken := "external_storage_s3_session_token"
	_ = viper.BindEnv(sessionToken, strings.ToUpper(sessionToken), "AWS_SESSION_TOKEN")
	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageS3SessionToken, tmprl.KeyExternalStorageS3SessionToken,
		viper.GetString(sessionToken), "Session token if using external storage with S3",
	)
	gh.HideCommandOutput(cmd, tmprl.KeyExternalStorageS3SessionToken)
}

func registerGCSExternalStorageFlags(cmd *cobra.Command, opts *rootOpts) {
	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageGCSBucket, tmprl.KeyExternalStorageGCSBucket,
		viper.GetString("external_storage_gcs_bucket"), "Name of the bucket if using external storage with GCS",
	)

	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageGCSDriverName, tmprl.KeyExternalStorageGCSDriverName,
		viper.GetString("external_storage_gcs_driver_name"), "Driver name if using external storage with GCS",
	)

	cmd.PersistentFlags().IntVar(
		&opts.ExternalStorageGCSMaxPayloadSize, tmprl.KeyExternalStorageGCSMaxPayloadSize,
		viper.GetInt("external_storage_gcs_max_payload_size"), "Maximum payload size if using external storage with GCS",
	)

	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageGCSEndpoint, tmprl.KeyExternalStorageGCSEndpoint,
		viper.GetString("external_storage_gcs_endpoint"), "Endpoint if using external storage with GCS",
	)

	cmd.PersistentFlags().StringVar(
		&opts.ExternalStorageGCSCredentialsFile, tmprl.KeyExternalStorageGCSCredentialsFile,
		viper.GetString("external_storage_gcs_credentials_file"), "Credentials file if using external storage with GCS",
	)

	cmd.PersistentFlags().BoolVar(
		&opts.ExternalStorageGCSNoAuthentication, tmprl.KeyExternalStorageGCSNoAuthentication,
		viper.GetBool("external_storage_gcs_no_authentication"), "Disable authentication if using external storage with GCS",
	)
}

func Execute() {
	rootCmd, closeLogger := newRootCmd()

	started := time.Now()
	err := rootCmd.Execute()
	if logFilePath != "" {
		if err != nil {
			log.Error().Err(err).Dur("duration", time.Since(started)).Msg("Command failed")
		} else {
			log.Info().Dur("duration", time.Since(started)).Msg("Command completed")
		}
	}
	if err != nil && logFilePath != "" {
		message := err.Error()
		if fatalErr, ok := errors.AsType[gh.FatalError](err); ok && fatalErr.Msg != "" {
			message = fatalErr.Msg
		}

		_, _ = fmt.Fprintf(
			rootCmd.ErrOrStderr(),
			"Error: %s\nSee log for details: %s\n",
			message,
			logFilePath,
		)
	}

	exitCode := gh.HandleFatalError(err)
	_ = closeLogger()

	if exitCode != 0 {
		os.Exit(exitCode)
	}
}
