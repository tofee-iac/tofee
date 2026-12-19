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
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/rs/zerolog/log"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/operatorservice/v1"
	"go.temporal.io/sdk/client"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// EnsureSearchAttributes creates missing definitions without changing existing
// types. Cloud discovery is preferred when an API key is supplied.
func EnsureSearchAttributes(ctx context.Context, c client.Client, namespace, apiKey string) error {
	var cloudErr error
	if apiKey != "" {
		found, err := ensureCloudSearchAttributes(ctx, namespace, apiKey)
		if found {
			return err
		}
		cloudErr = fmt.Errorf("cloud search attributes: %w", err)
		log.Debug().Err(err).Str("namespace", namespace).
			Msg("Cloud discovery failed; trying the self-hosted Operator API")
	}
	if err := ensureSelfHostedSearchAttributes(ctx, c, namespace); err != nil {
		return errors.Join(cloudErr, fmt.Errorf("self-hosted search attributes: %w", err))
	}
	return nil
}

func ensureSelfHostedSearchAttributes(ctx context.Context, c client.Client, namespace string) error {
	for {
		response, err := c.OperatorService().ListSearchAttributes(ctx, &operatorservice.ListSearchAttributesRequest{
			Namespace: namespace,
		})
		if err != nil {
			return fmt.Errorf("list search attributes: %w", err)
		}
		missing, err := missingSearchAttributes(response.GetCustomAttributes())
		if err != nil || len(missing) == 0 {
			return err
		}
		log.Info().Str("namespace", namespace).Strs("attributes", slices.Sorted(maps.Keys(missing))).
			Msg("Creating missing self-hosted search attributes")
		_, err = c.OperatorService().AddSearchAttributes(ctx, &operatorservice.AddSearchAttributesRequest{
			Namespace: namespace, SearchAttributes: missing,
		})
		if err != nil && status.Code(err) != codes.AlreadyExists {
			return fmt.Errorf("create search attributes: %w", err)
		}
		if err := waitSearchAttributes(ctx, time.Second); err != nil {
			return err
		}
	}
}

func missingSearchAttributes[T ~int32](registered map[string]T) (map[string]enums.IndexedValueType, error) {
	missing := make(map[string]enums.IndexedValueType)
	var failures []error
	for _, name := range slices.Sorted(maps.Keys(searchAttributes)) {
		expected := searchAttributes[name]
		actual, exists := registered[name.String()]
		if !exists {
			missing[name.String()] = expected
			continue
		}
		if actual := enums.IndexedValueType(actual); actual != expected {
			failures = append(failures, fmt.Errorf("search attribute %s has type %s; expected %s", name, actual, expected))
		}
	}
	return missing, errors.Join(failures...)
}

func waitSearchAttributes(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("wait for search attribute preparation: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}
