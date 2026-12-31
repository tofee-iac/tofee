# Tofee Helm chart

Durable infrastructure as code

Deploys Tofee workers against an existing Temporal service. The default setup uses
one worker with temporary execution storage and a bundled RustFS instance for
external payloads. See the [project README](../../README.md) for CLI usage.

## Install

Create your own `values.yaml` with the Temporal address:

```yaml
config:
  temporal-address: temporal.example.com:7233
```

From a repository checkout, with Helm and access to a Kubernetes cluster:

```sh
helm repo add rustfs https://charts.rustfs.com
helm dependency build charts/tofee
helm upgrade --install tofee ./charts/tofee \
  --namespace tofee --create-namespace \
  --set image.tag=branch-main \
  --values values.yaml --wait --wait-for-jobs
```

This uses the main branch image. Set `image.tag` to a release tag when deploying
a released version. The worker image includes OpenTofu. The chart creates the
RustFS payload bucket on each install or upgrade and succeeds if it already exists. Bundled credentials and
storage defaults are intended for evaluation. All RustFS subchart values can be
overridden under `rustfs`; see its [chart documentation](https://github.com/rustfs/rustfs/tree/main/helm/rustfs).

## Configuration

`config` maps worker flags to values. `envvars` accepts Kubernetes environment
variable entries, including Secret references. Helm replaces lists, so specifying
`envvars` replaces the default list. Set any required connection values through
`config` or your replacement list.

The worker prepares search attributes on startup. Use
`config.skip-search-attributes: true` when they are provisioned separately.

### Existing RustFS credentials

```yaml
rustfs:
  secret:
    existingSecret: rustfs-credentials
```

Create that Secret in the release namespace with keys `RUSTFS_ACCESS_KEY` and
`RUSTFS_SECRET_KEY`. RustFS, the bucket Job and the worker use the same Secret;
the chart's credential values are ignored.

### Existing S3-compatible storage

```yaml
rustfs:
  enabled: false
config:
  temporal-address: temporal.example.com:7233
  external-storage: s3
  external-storage-s3-bucket: tofee
  external-storage-s3-region: eu-west-2
envvars:
  - name: AWS_ACCESS_KEY_ID
    valueFrom:
      secretKeyRef:
        name: payload-storage
        key: access-key-id
  - name: AWS_SECRET_ACCESS_KEY
    valueFrom:
      secretKeyRef:
        name: payload-storage
        key: secret-access-key
```

For a custom endpoint, also set `config.external-storage-s3-endpoint` and, if
required, `config.external-storage-s3-use-path-style: true`. Standard AWS credential
resolution can be used instead of the Secret. The bucket must already exist.
Configure clients with access to the same bucket and matching converter settings.

### Worker execution storage

The default `emptyDir` supports one worker with autoscaling and the worker
controller disabled. Its files disappear when the Pod is replaced.

For multiple workers or replacement without losing execution files, supply a
shared volume accessible to every worker, for example an existing PVC:

```yaml
tmpVolume:
  source:
    emptyDir: null
    persistentVolumeClaim:
      claimName: tofee-execution
```

Set `emptyDir: null` to remove Helm's default when choosing another volume source.
You provide the volume and its access mode; multiple workers need shared access.
Execution files are separate from RustFS's payload storage.

### Temporal Worker Controller

Set `controller.enabled: true` to create a `WorkerDeployment` and `Connection`
instead of a Deployment. Install the Temporal Worker Controller and its CRDs
first, configure shared execution storage, and set both the worker's `config`
connection settings and `controller.connection` settings. The controller does not
supply credentials to the worker process.

Without the controller, activate each published worker version after it starts
polling. Use the Build ID from the worker startup log and your Temporal connection
settings:

```sh
temporal worker deployment set-current-version \
  --address temporal.example.com:7233 --namespace default \
  --deployment-name tofee --build-id "WORKER_GIT_COMMIT"
```

The deployment name defaults to `tofee`; use your configured `deployment-name`
if changed. Repeat this on upgrades and keep older workers available while
workflows remain pinned to them. The controller manages promotion when enabled.

## Upgrade and uninstall

Repeat the install command with your updated values to upgrade. Remove the worker
release with `helm uninstall tofee --namespace tofee`. Uninstalling workers does not
destroy managed infrastructure or close its Temporal workspaces.

## Requirements

| Repository | Name | Version | Condition |
|------------|------|---------|-----------|
| https://charts.rustfs.com | rustfs | ^1.0.0 | rustfs.enabled |

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| affinity | object | `{}` | Node affinity |
| autoscaling.enabled | bool | `false` | Autoscaling enabled |
| autoscaling.maxReplicas | int | `100` | Maximum replicas |
| autoscaling.minReplicas | int | `1` | Minimum replicas |
| autoscaling.targetCPUUtilizationPercentage | int | `80` | When to trigger a new replica |
| config | object | `{}` | Accepts any of the worker command line arguments |
| controller.connection.apiKeySecretRef.key | string | `"api-key"` | API key entry in the controller Secret |
| controller.connection.apiKeySecretRef.name | string | `""` | Existing controller API key Secret; mutually exclusive with mutualTLSSecretRef |
| controller.connection.hostPort | string | `"temporal.temporal.svc.cluster.local:7233"` | Temporal address used by the controller; configure the worker separately through config or envvars |
| controller.connection.mutualTLSSecretRef.name | string | `""` | Existing controller mTLS Secret; mutually exclusive with apiKeySecretRef |
| controller.enabled | bool | `false` | Use Temporal Worker Controller resources instead of a Deployment; requires shared execution storage |
| controller.rollout.steps | list | `[{"pauseDuration":"5m","rampPercentage":10},{"pauseDuration":"10m","rampPercentage":50}]` | Progressive rollout steps |
| controller.rollout.strategy | string | `"Progressive"` | Controller rollout strategy |
| controller.sunset.deleteDelay | string | `"24h"` | Delay before the controller deletes an old worker version |
| controller.sunset.scaledownDelay | string | `"1h"` | Delay before the controller scales down an old worker version |
| controller.workerOptions.temporalNamespace | string | `"default"` | Temporal namespace used by the controller |
| envvars | list | `[{"name":"LOG_LEVEL","value":"info"},{"name":"TEMPORAL_ADDRESS","value":"temporal.temporal.svc.cluster.local:7233"}]` | Additional environment variables |
| fullnameOverride | string | `""` | String to fully override names |
| image.pullPolicy | string | `"IfNotPresent"` | Image pull policy |
| image.repository | string | `"ghcr.io/tofee-iac/tofee"` | Worker image repository; includes OpenTofu |
| image.tag | string | `""` | Worker image tag; defaults to the chart appVersion, then Version |
| imagePullSecrets | list | `[]` | Docker registry secret names |
| livenessProbe.httpGet.path | string | `"/livez"` | Path to demonstrate app liveness |
| livenessProbe.httpGet.port | string | `"health"` | Port to demonstrate app liveness |
| nameOverride | string | `""` | String to partially override name |
| nodeSelector | object | `{}` | Node selector |
| podAnnotations | object | `{}` | Additional Pod annotations |
| podLabels | object | `{}` | Additional Pod labels |
| podSecurityContext | object | `{"fsGroup":1000,"runAsNonRoot":true,"seccompProfile":{"type":"RuntimeDefault"}}` | Pod security context |
| readinessProbe.httpGet.path | string | `"/readyz"` | Path to demonstrate app readiness |
| readinessProbe.httpGet.port | string | `"health"` | Port to demonstrate app readiness |
| replicaCount | int | `1` | Worker replicas; emptyDir requires exactly one |
| resources | object | `{}` | Configure resources available |
| rustfs.bucket | string | `"tofee"` | External payload bucket name; required when RustFS is enabled |
| rustfs.enabled | bool | `true` | Deploy bundled RustFS and create the payload bucket |
| rustfs.mode.distributed.enabled | bool | `false` | Enable distributed RustFS; disable standalone mode when enabling this |
| rustfs.mode.standalone.enabled | bool | `true` | Enable standalone RustFS |
| rustfs.replicaCount | int | `1` | RustFS replicas |
| rustfs.secret.existingSecret | string | `""` | Existing Secret with RUSTFS_ACCESS_KEY and RUSTFS_SECRET_KEY; overrides credential values below |
| rustfs.secret.rustfs.access_key | string | `"tofee"` | RustFS access key for evaluation; ignored when existingSecret is set |
| rustfs.secret.rustfs.secret_key | string | `"tofeesecret"` | RustFS secret key for evaluation; ignored when existingSecret is set |
| rustfs.storageclass.name | string | `""` | Empty uses the cluster's default StorageClass |
| securityContext | object | `{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]},"readOnlyRootFilesystem":true,"runAsNonRoot":true,"seccompProfile":{"type":"RuntimeDefault"}}` | Worker container security context |
| service.health.port | int | `3000` | Health service port |
| service.metrics.port | int | `9090` | Metrics service port |
| service.type | string | `"ClusterIP"` | Service type |
| serviceAccount.annotations | object | `{}` | Annotations to add to the service account |
| serviceAccount.automount | bool | `true` | Automatically mount a ServiceAccount's API credentials? |
| serviceAccount.create | bool | `true` | Specifies whether a service account should be created |
| serviceAccount.name | string | `""` | The name of the service account to use. If not set and create is true, a name is generated using the fullname template |
| startupProbe | object | `{"failureThreshold":18,"httpGet":{"path":"/livez","port":"health"},"periodSeconds":10}` | Allow up to three minutes for worker initialisation, including search attribute preparation |
| startupProbe.failureThreshold | int | `18` | Consecutive failures before restarting the container; liveness and readiness probes wait until startup succeeds |
| startupProbe.httpGet.path | string | `"/livez"` | Liveness endpoint used to confirm startup has completed |
| startupProbe.httpGet.port | string | `"health"` | Named port serving the health endpoints |
| startupProbe.periodSeconds | int | `10` | Seconds between startup checks |
| tmpVolume.directory | string | `"/data"` | Worker execution directory |
| tmpVolume.source | object | `{"emptyDir":{}}` | Kubernetes volume source; emptyDir is intended for single-worker evaluation |
| tolerations | list | `[]` | Pod tolerations |
| volumeMounts | list | `[]` | Additional volumeMounts on the output Deployment definition. |
| volumes | list | `[]` | Additional volumes on the output Deployment definition. |
