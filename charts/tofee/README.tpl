# Tofee Helm chart

{{ template "chart.description" . }}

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

{{ template "chart.requirementsSection" . }}

{{ template "chart.valuesSection" . }}

{{ template "helm-docs.versionFooter" . }}
