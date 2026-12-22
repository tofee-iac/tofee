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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	cloudservice "go.temporal.io/cloud-sdk/api/cloudservice/v1"
	cloudnamespace "go.temporal.io/cloud-sdk/api/namespace/v1"
	"go.temporal.io/cloud-sdk/api/operation/v1"
	"google.golang.org/grpc"
)

type searchAttributeCloudClient struct {
	cloudservice.CloudServiceClient
	namespace *cloudnamespace.Namespace
	updates   []*cloudservice.UpdateNamespaceRequest
	updateErr error
	state     operation.AsyncOperation_State
}

const (
	testCloudOperationID = "operation"
)

func (c *searchAttributeCloudClient) GetNamespace(context.Context, *cloudservice.GetNamespaceRequest,
	...grpc.CallOption,
) (*cloudservice.GetNamespaceResponse, error) {
	return &cloudservice.GetNamespaceResponse{Namespace: c.namespace}, nil
}

func (c *searchAttributeCloudClient) UpdateNamespace(_ context.Context, request *cloudservice.UpdateNamespaceRequest,
	_ ...grpc.CallOption,
) (*cloudservice.UpdateNamespaceResponse, error) {
	c.updates = append(c.updates, request)
	if c.updateErr != nil {
		return nil, c.updateErr
	}
	c.namespace = &cloudnamespace.Namespace{Spec: request.Spec, ResourceVersion: "next-version"}
	return &cloudservice.UpdateNamespaceResponse{AsyncOperation: &operation.AsyncOperation{Id: testCloudOperationID}}, nil
}

func (c *searchAttributeCloudClient) GetAsyncOperation(context.Context, *cloudservice.GetAsyncOperationRequest,
	...grpc.CallOption,
) (*cloudservice.GetAsyncOperationResponse, error) {
	return &cloudservice.GetAsyncOperationResponse{AsyncOperation: &operation.AsyncOperation{State: c.state}}, nil
}

func TestPrepareCloudSearchAttributes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name                       string
		complete, noSpec, rejected bool
		updates                    int
		invalid                    bool
	}{
		{name: "create missing", updates: 1},
		{name: "already present", complete: true},
		{name: "missing configuration", noSpec: true, invalid: true},
		{name: "API rejected", rejected: true, updates: 1, invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			spec := &cloudnamespace.NamespaceSpec{SearchAttributes: map[string]cloudnamespace.NamespaceSpec_SearchAttributeType{
				"UserAttribute": cloudnamespace.NamespaceSpec_SearchAttributeType(2),
			}}
			if tt.complete {
				for name, kind := range searchAttributes {
					spec.SearchAttributes[name.String()] = cloudnamespace.NamespaceSpec_SearchAttributeType(kind)
				}
			}
			current := &cloudnamespace.Namespace{Spec: spec, ResourceVersion: "original-version"}
			if tt.noSpec {
				current.Spec = nil
			}
			c := &searchAttributeCloudClient{namespace: current, state: operation.AsyncOperation_STATE_FULFILLED}
			if tt.rejected {
				c.updateErr = errors.New("permission denied")
			}
			err := prepareCloudSearchAttributes(t.Context(), c, "test-namespace", current)
			assert.Equal(t, tt.invalid, err != nil)
			require.Len(t, c.updates, tt.updates)
			if len(c.updates) > 0 {
				update := c.updates[0]
				assert.Equal(t, "original-version", update.ResourceVersion)
				assert.Equal(t, "test-namespace", update.Namespace)
				assert.Equal(t, spec.SearchAttributes["UserAttribute"], update.Spec.SearchAttributes["UserAttribute"])
				assert.NotContains(t, spec.SearchAttributes, SA_REVISION_ID.String(), "original namespace must remain unchanged")
				for name, kind := range searchAttributes {
					assert.Equal(t, cloudnamespace.NamespaceSpec_SearchAttributeType(kind), update.Spec.SearchAttributes[name.String()])
				}
			}
		})
	}
}

func TestCloudSearchAttributeOperation(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, id string
		state    operation.AsyncOperation_State
		invalid  bool
	}{
		{"fulfilled", testCloudOperationID, operation.AsyncOperation_STATE_FULFILLED, false},
		{"no operation ID", "", operation.AsyncOperation_STATE_FULFILLED, true},
		{"unexpected state", testCloudOperationID, operation.AsyncOperation_State(99), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := &searchAttributeCloudClient{state: tt.state}
			assert.Equal(t, tt.invalid, waitCloudSearchAttributes(t.Context(), c, tt.id) != nil)
		})
	}
}
