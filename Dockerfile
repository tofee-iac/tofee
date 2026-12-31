# Copyright 2026 Tofee authors <https://github.com/tofee-iac/tofee/graphs/contributors>
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

ARG TOFU_VERSION=minimal
FROM ghcr.io/opentofu/opentofu:${TOFU_VERSION} AS tofu

FROM golang AS builder
ARG GIT_COMMIT
ARG GIT_REPO="github.com/tofee-iac/tofee"
ARG PROJECT_NAME="tofee"
ARG VERSION
ENV CGO_ENABLED=0
ENV GOOS=linux
ENV GOCACHE=/go/.cache
ENV PROJECT_NAME="${PROJECT_NAME}"
USER 1000
WORKDIR /go/app
COPY --chown=1000:1000 . .
RUN go generate ./... \
  && go build \
  -ldflags \
  "-w -s -X $GIT_REPO/cmd.Version=$VERSION -X $GIT_REPO/cmd.GitCommit=$GIT_COMMIT" \
  -o /go/bin/tofee
COPY --from=tofu /usr/local/bin/tofu /usr/local/bin/tofu
COPY --from=cosmtrek/air /go/bin/air /go/bin/air
ENTRYPOINT [ "air" ]

FROM scratch
ARG GIT_COMMIT
ARG VERSION
ENV GIT_COMMIT="${GIT_COMMIT}"
ENV VERSION="${VERSION}"
WORKDIR /app
COPY --from=tofu /usr/local/bin/tofu /usr/local/bin/tofu
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /go/bin/tofee /app
USER 65532
ENTRYPOINT [ "/app/tofee" ]
