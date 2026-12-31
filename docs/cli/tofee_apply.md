## tofee apply

Creates or updates infrastructure

```
tofee apply [plan-id] [flags]
```

### Options

```
      --auto-approve[=true|false]         Skip interactive approval of plan before applying
  -f, --file-path string                  Path to Terraform files (default ".")
      --heartbeat-timeout duration        Maximum time without an Activity heartbeat; zero uses the default (default 1m0s)
  -h, --help[=true|false]                 help for apply
      --input[=true|false]                Prompt for missing required variables when running interactively (default true)
      --lock-timeout duration             Maximum time to wait to acquire the state lock; zero disables waiting
      --max-attempts int32                Maximum attempts including the initial attempt; 1 disables retries (default 5)
  -o, --output string                     Output format: table, json, yaml (default "table")
      --refresh-stale-plan[=true|false]   Replan the current checkout and apply only if the approved changes are equivalent
      --retry-backoff float               Retry delay multiplier; must be at least 1 (default 2)
      --retry-interval duration           Initial delay before retrying a failed execution (default 1s)
      --retry-max-interval duration       Maximum delay between execution attempts (default 1m0s)
      --timeout duration                  Maximum duration of each execution attempt, for example 30m or 2h (default 1h0m0s)
      --var string                        Set an input variable as name=value; may be repeated
      --var-file string                   Load a local HCL or JSON variable file; may be repeated
```

### Options inherited from parent commands

```
      --codec-endpoint string                                 Remote codec server endpoint
      --codec-headers stringToString                          Remote codec server headers (default ***)
      --convert-data string                                   Data conversion mode: "", "aes", or "remote"
      --convert-failure-data[=true|false]                     Convert failure payloads as well as workflow data (disable for readable UI errors) (default true)
      --converter-key-path string                             Path to conversion keys to encrypt Temporal data with AES (default "keys.yaml")
      --data-dir string                                       Directory for local Tofee data (default ".tofee")
      --external-storage string                               External storage type
      --external-storage-gcs-bucket string                    Name of the bucket if using external storage with GCS
      --external-storage-gcs-credentials-file string          Credentials file if using external storage with GCS
      --external-storage-gcs-driver-name string               Driver name if using external storage with GCS
      --external-storage-gcs-endpoint string                  Endpoint if using external storage with GCS
      --external-storage-gcs-max-payload-size int             Maximum payload size if using external storage with GCS
      --external-storage-gcs-no-authentication[=true|false]   Disable authentication if using external storage with GCS
      --external-storage-payload-size-threshold int           Configure size threshold to send to external storage. Defaults to 256KB
      --external-storage-s3-access-key-id string              Access key ID if using external storage with S3
      --external-storage-s3-bucket string                     Name of the bucket if using external storage with S3
      --external-storage-s3-driver-name string                Driver name if using external storage with S3
      --external-storage-s3-endpoint string                   Endpoint if using external storage with S3
      --external-storage-s3-max-payload-size int              Maximum payload size if using external storage with S3
      --external-storage-s3-region string                     Region if using external storage with S3
      --external-storage-s3-secret-access-key string          Secret access key if using external storage with S3
      --external-storage-s3-session-token string              Session token if using external storage with S3
      --external-storage-s3-use-path-style[=true|false]       Use path style if using external storage with S3
      --health-listen-address string                          Address of health server. If the port is 0, a random available port is assigned. (default "0.0.0.0:3000")
  -l, --log-level string                                      Set log level (default "info")
      --metrics-listen-address string                         Address of Prometheus metrics server. If the port is 0, a random available port is assigned. (default "0.0.0.0:9090")
      --metrics-prefix string                                 Prefix for metrics
      --no-color[=true|false]                                 Disable colour in human-readable output
  -H, --temporal-address string                               Address of the Temporal server (default "localhost:7233")
      --temporal-api-key string                               API key for Temporal authentication
  -n, --temporal-namespace string                             Temporal namespace to use (default "default")
      --temporal-server-name string                           Override the TLS server name (SNI) used for certificate validation. Required when the endpoint address does not match the certificate hostname, for example AWS PrivateLink.
      --temporal-tls[=true|false]                             Enable TLS Temporal connection
      --tls-client-cert-path string                           Path to mTLS client cert, usually ending in .pem
      --tls-client-key-path string                            Path to mTLS client key, usually ending in .key
```

### SEE ALSO

* [tofee](tofee.md)	 - Durable infrastructure as code

