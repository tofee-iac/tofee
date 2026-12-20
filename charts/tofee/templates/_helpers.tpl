{*
 Copyright 2026 Tofee authors <https://github.com/tofee-iac/tofee/graphs/contributors>

 Licensed under the Apache License, Version 2.0 (the "License");
 you may not use this file except in compliance with the License.
 You may obtain a copy of the License at

     http://www.apache.org/licenses/LICENSE-2.0

 Unless required by applicable law or agreed to in writing, software
 distributed under the License is distributed on an "AS IS" BASIS,
 WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 See the License for the specific language governing permissions and
 limitations under the License.
*}

{{/*
Expand the name of the chart.
*/}}
{{- define "tofee.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "tofee.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "tofee.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "tofee.labels" -}}
helm.sh/chart: {{ include "tofee.chart" . }}
{{ include "tofee.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "tofee.selectorLabels" -}}
app.kubernetes.io/name: {{ include "tofee.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "tofee.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "tofee.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Render the shared Pod template used by both Deployment and WorkerDeployment.
*/}}
{{- define "tofee.podTemplate" -}}
template:
  metadata:
    annotations:
      # Prefill the Prometheus annotations. To activate, you will need to set:
      # prometheus.io/scrape: "true"
      prometheus.io/path: "/metrics"
      prometheus.io/port: {{ .Values.service.metrics.port | quote }}
    {{- with .Values.podAnnotations }}
      {{- toYaml . | nindent 8 }}
    {{- end }}
    labels:
      {{- include "tofee.labels" . | nindent 8 }}
      {{- with .Values.podLabels }}
      {{- toYaml . | nindent 8 }}
      {{- end }}
  spec:
    {{- with .Values.imagePullSecrets }}
    imagePullSecrets:
      {{- toYaml . | nindent 8 }}
    {{- end }}
    serviceAccountName: {{ include "tofee.serviceAccountName" . }}
    {{- with .Values.podSecurityContext }}
    securityContext:
      {{- toYaml . | nindent 8 }}
    {{- end }}
    containers:
      - name: {{ .Chart.Name }}
        {{- with .Values.securityContext }}
        securityContext:
          {{- toYaml . | nindent 12 }}
        {{- end }}
        image: "{{ .Values.image.repository }}:{{ .Values.image.tag | default (.Chart.AppVersion | default .Chart.Version) }}"
        imagePullPolicy: {{ .Values.image.pullPolicy }}
        args:
          - worker
          - {{ printf "--tmp-dir=%v" .Values.tmpVolume.directory | quote }}
        {{- range $key, $value := omit .Values.config "tmp-dir" }}
          - {{ printf "--%s=%v" $key $value | quote }}
        {{- end }}
        env:
          - name: HEALTH_LISTEN_ADDRESS
            value: {{ printf "0.0.0.0:%.0f" .Values.service.health.port | quote }}
          - name: METRICS_LISTEN_ADDRESS
            value: {{ printf "0.0.0.0:%.0f" .Values.service.metrics.port | quote }}
        {{- with .Values.envvars }}
          {{- toYaml . | nindent 10 }}
        {{- end }}
        ports:
          - name: health
            containerPort: {{ .Values.service.health.port }}
            protocol: TCP
          - name: metrics
            containerPort: {{ .Values.service.metrics.port }}
            protocol: TCP
        {{- with .Values.startupProbe }}
        startupProbe:
          {{- toYaml . | nindent 12 }}
        {{- end }}
        {{- with .Values.livenessProbe }}
        livenessProbe:
          {{- toYaml . | nindent 12 }}
        {{- end }}
        {{- with .Values.readinessProbe }}
        readinessProbe:
          {{- toYaml . | nindent 12 }}
        {{- end }}
        {{- with .Values.resources }}
        resources:
          {{- toYaml . | nindent 12 }}
        {{- end }}
        volumeMounts:
          - mountPath: {{ .Values.tmpVolume.directory }}
            name: datadir
        {{- with .Values.volumeMounts }}
          {{- toYaml . | nindent 10 }}
        {{- end }}
    volumes:
      # Tofee requires a place to clone data and download providers
      - name: datadir
        persistentVolumeClaim:
          claimName: {{ include "tofee.tmpClaimName" . | quote }}
    {{- with .Values.volumes }}
      {{- toYaml . | nindent 6 }}
    {{- end }}
    {{- with .Values.nodeSelector }}
    nodeSelector:
      {{- toYaml . | nindent 8 }}
    {{- end }}
    {{- with .Values.affinity }}
    affinity:
      {{- toYaml . | nindent 8 }}
    {{- end }}
    {{- with .Values.tolerations }}
    tolerations:
      {{- toYaml . | nindent 8 }}
    {{- end }}
{{- end }}

{{- define "tofee.tmpClaimName" -}}
{{- .Values.tmpVolume.existingClaim | default (printf "%s-tmp" (include "tofee.fullname" .)) -}}
{{- end }}

{{- define "tofee.tmpStorageClassName" -}}
{{- printf "%s-%s-tmp" .Release.Namespace (include "tofee.fullname" .) -}}
{{- end }}

{{/*
Namespace-qualify the bundled NFS provisioner's resource names.
*/}}
{{- define "nfs-provisioner.fullname" -}}
{{- $name := printf "%s-%s-storage" .Release.Namespace .Release.Name -}}
{{- printf "%s-%s" ($name | trunc 52 | trimSuffix "-") ($name | sha256sum | trunc 10) -}}
{{- end }}
