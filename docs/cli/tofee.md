## tofee

Durable infrastructure as code

### Options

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
  -h, --help[=true|false]                                     help for tofee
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
  -v, --version[=true|false]                                  version for tofee
```

### SEE ALSO

* [tofee apply](tofee_apply.md)	 - Creates or updates infrastructure
* [tofee completion](tofee_completion.md)	 - Generate the autocompletion script for the specified shell
* [tofee destroy](tofee_destroy.md)	 - Destroy previously-created infrastructure
* [tofee import](tofee_import.md)	 - Import an existing resource into the workspace
* [tofee output](tofee_output.md)	 - Show recorded workspace outputs
* [tofee plan](tofee_plan.md)	 - Generate an execution plan
* [tofee refresh](tofee_refresh.md)	 - Use plan --refresh-only instead
* [tofee show](tofee_show.md)	 - Show recorded workspace resources and outputs
* [tofee state](tofee_state.md)	 - Advanced state management
* [tofee taint](tofee_taint.md)	 - Use plan --replace instead
* [tofee untaint](tofee_untaint.md)	 - Clear the tainted status of a resource in the selected workspace
* [tofee version](tofee_version.md)	 - Displays version information
* [tofee worker](tofee_worker.md)	 - Run the Temporal Worker
* [tofee workspace](tofee_workspace.md)	 - Workspace management

