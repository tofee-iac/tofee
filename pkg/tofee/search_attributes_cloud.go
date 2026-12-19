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

package tofee

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/rs/zerolog/log"
	cloudservice "go.temporal.io/cloud-sdk/api/cloudservice/v1"
	cloudnamespace "go.temporal.io/cloud-sdk/api/namespace/v1"
	"go.temporal.io/cloud-sdk/api/operation/v1"
	"go.temporal.io/cloud-sdk/cloudclient"
	"google.golang.org/protobuf/proto"
)

// The boolean reports successful discovery, so provisioning errors never cause
// fallback to another API.
func ensureCloudSearchAttributes(ctx context.Context, namespace, apiKey string) (bool, error) {
	c, err := cloudclient.New(cloudclient.Options{APIKey: apiKey})
	if err != nil {
		return false, fmt.Errorf("create Cloud Ops client: %w", err)
	}
	defer func() {
		if err := c.Close(); err != nil {
			log.Warn().Err(err).Msg("Error closing Cloud Ops client")
		}
	}()

	discoveryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	response, err := c.CloudService().GetNamespace(discoveryCtx, &cloudservice.GetNamespaceRequest{Namespace: namespace})
	cancel()
	if err != nil {
		return false, fmt.Errorf("read namespace configuration: %w", err)
	}

	return true, prepareCloudSearchAttributes(ctx, c.CloudService(), namespace, response.GetNamespace())
}

func prepareCloudSearchAttributes(
	ctx context.Context,
	c cloudservice.CloudServiceClient,
	namespace string,
	current *cloudnamespace.Namespace,
) error {
	for {
		if current.GetSpec() == nil {
			return fmt.Errorf("cloud namespace %q has no configuration", namespace)
		}
		if id := current.GetAsyncOperationId(); id != "" {
			if err := waitCloudSearchAttributes(ctx, c, id); err != nil {
				return err
			}
			response, err := c.GetNamespace(ctx, &cloudservice.GetNamespaceRequest{Namespace: namespace})
			if err != nil {
				return fmt.Errorf("read Cloud namespace after pending update: %w", err)
			}
			current = response.GetNamespace()
			if current.GetSpec() == nil {
				return fmt.Errorf("cloud namespace %q has no configuration", namespace)
			}
		}
		missing, err := missingSearchAttributes(current.GetSpec().GetSearchAttributes())
		if err != nil || len(missing) == 0 {
			return err
		}

		spec := proto.Clone(current.GetSpec()).(*cloudnamespace.NamespaceSpec)
		if spec.SearchAttributes == nil {
			spec.SearchAttributes = make(map[string]cloudnamespace.NamespaceSpec_SearchAttributeType)
		}
		for name, kind := range missing {
			// The Cloud and server enums share the same search attribute type values.
			spec.SearchAttributes[name] = cloudnamespace.NamespaceSpec_SearchAttributeType(kind)
		}
		log.Info().Str("namespace", namespace).Strs("attributes", slices.Sorted(maps.Keys(missing))).
			Msg("Creating missing Temporal Cloud search attributes")
		updated, err := c.UpdateNamespace(ctx, &cloudservice.UpdateNamespaceRequest{
			Namespace: namespace, Spec: spec, ResourceVersion: current.GetResourceVersion(),
		})
		if err != nil {
			return fmt.Errorf("update Cloud namespace search attributes: %w", err)
		}
		if err := waitCloudSearchAttributes(ctx, c, updated.GetAsyncOperation().GetId()); err != nil {
			return err
		}
		response, err := c.GetNamespace(ctx, &cloudservice.GetNamespaceRequest{Namespace: namespace})
		if err != nil {
			return fmt.Errorf("read updated Cloud namespace: %w", err)
		}
		current = response.GetNamespace()
	}
}

func waitCloudSearchAttributes(ctx context.Context, c cloudservice.CloudServiceClient, id string) error {
	if id == "" {
		return fmt.Errorf("cloud namespace update returned no operation ID")
	}
	for {
		response, err := c.GetAsyncOperation(ctx, &cloudservice.GetAsyncOperationRequest{AsyncOperationId: id})
		if err != nil {
			return fmt.Errorf("read Cloud namespace update %s: %w", id, err)
		}
		op := response.GetAsyncOperation()
		switch op.GetState() {
		case operation.AsyncOperation_STATE_FULFILLED:
			return nil
		case operation.AsyncOperation_STATE_PENDING, operation.AsyncOperation_STATE_IN_PROGRESS:
			// Continue waiting below.
		default:
			return fmt.Errorf("cloud namespace update %s ended in %s: %s", id, op.GetState(), op.GetFailureReason())
		}
		delay := op.GetCheckDuration().AsDuration()
		if delay <= 0 {
			delay = time.Second
		}
		if err := waitSearchAttributes(ctx, delay); err != nil {
			return err
		}
	}
}
