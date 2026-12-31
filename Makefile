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

TMP_IMG ?= ttl.sh/tofee
TMP_IMG_TAG ?= 24h

cruft-update:
ifeq (,$(wildcard .cruft.json))
	@echo "Cruft not configured"
else
	@cruft check || cruft update --skip-apply-ask --refresh-private-variables
endif
.PHONY: cruft-update

docs:
	@go run . generate-docs
.PHONY: docs

drift:
	@temporal workflow execute \
		--type DriftWorkflow \
		--task-queue tofee \
		--workflow-id drift-$(shell date +%s) \
		--input '{"workspace":"default","mode":"notify","notifyTargets":["notify.noop"]}'
.PHONY: drift

helm:
	@touch values.example.yaml

	@helm upgrade \
		--cleanup-on-fail \
		--create-namespace \
		--install \
		--namespace tofee \
		--reset-values \
		--rollback-on-failure \
		--set image.pullPolicy=Always \
		--set image.repository=${TMP_IMG} \
		--set image.tag=${TMP_IMG_TAG} \
		--values=values.example.yaml \
		--wait \
		--wait-for-jobs \
		tofee ./charts/tofee
.PHONY: helm

helm-img:
	@docker build -t "${TMP_IMG}:${TMP_IMG_TAG}" .
	@docker push "${TMP_IMG}:${TMP_IMG_TAG}"
.PHONY: helm-img

install:
	@helm repo add rusftfs \
    	https://charts.rustfs.com

	@helm dependency build charts/tofee
.PHONY: install

minikube:
	@$(MAKE) install

	@echo "Starting Minikube"
	@minikube profile list | grep minikube | grep OK || minikube start --container-runtime=docker

	@echo "Installing Temporal"
	@kubectl apply -f ./dev/k8s/

	@echo "Installing Cert Manager"
	@helm upgrade \
		--cleanup-on-fail \
		--create-namespace \
		--install \
		--namespace cert-manager \
		--rollback-on-failure \
		--set crds.enabled=true \
		--version ^v1.20.0 \
		--wait \
		cert-manager oci://quay.io/jetstack/charts/cert-manager

	@echo "Installing Temporal Worker Controller CRDs"
	@helm upgrade \
		--cleanup-on-fail \
		--create-namespace \
		--install \
		--namespace tofee \
		--rollback-on-failure \
		--version ^0.35.0 \
		--wait \
		temporal-worker-controller-crds oci://docker.io/temporalio/temporal-worker-controller-crds

	@echo "Installing Temporal Worker Controller"
	@helm upgrade \
		--cleanup-on-fail \
		--create-namespace \
		--install \
		--namespace tofee \
		--rollback-on-failure \
		--set replicas=1 \
		--version ^0.35.0 \
		--wait \
		temporal-worker-controller oci://docker.io/temporalio/temporal-worker-controller

	@echo "Install Floci"
	@rm -Rf /tmp/floci
	@git clone --depth 1 https://github.com/floci-io/floci.git /tmp/floci

	@helm upgrade \
		--cleanup-on-fail \
		--create-namespace \
		--install \
		--namespace floci \
		--rollback-on-failure \
		--wait \
		floci /tmp/floci/charts/floci
	@helm test floci --namespace floci

	@echo "Installing Floci console"
	@kubectl apply --namespace floci -f ./dev/floci-ui.yaml
	@kubectl rollout status --namespace floci deployment/floci-ui --timeout=120s
.PHONY: minikube

minikube-destroy:
	@minikube delete
.PHONY: minikube-destroy
