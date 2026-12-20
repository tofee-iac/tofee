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

package workflows

import (
	"fmt"
	"math"
	"time"

	"go.temporal.io/sdk/temporal"
)

type CommonInput struct {
	CommonRetryPolicy
	CommonTimeout

	Snapshot []byte `json:"snapshot"`
}

func (c *CommonInput) Validate() error {
	if len(c.Snapshot) == 0 {
		return fmt.Errorf("configuration snapshot is required")
	}

	return c.ValidateOptions()
}

func (c *CommonInput) ValidateOptions() error {
	if err := c.CommonTimeout.Validate(); err != nil {
		return err
	}

	return c.CommonRetryPolicy.Validate()
}

type CommonRetryPolicy struct {
	MaxAttempts      int32         `json:"maxAttempts,omitempty"`
	RetryInterval    time.Duration `json:"retryInterval,omitempty"`
	RetryMaxInterval time.Duration `json:"retryMaxInterval,omitempty"`
	RetryBackoff     float64       `json:"retryBackoff,omitempty"`
}

func (c CommonRetryPolicy) RetryPolicy() *temporal.RetryPolicy {
	policy := &temporal.RetryPolicy{
		InitialInterval:    c.RetryInterval,
		BackoffCoefficient: c.RetryBackoff,
		MaximumInterval:    c.RetryMaxInterval,
		MaximumAttempts:    c.MaxAttempts,
	}

	if policy.InitialInterval == 0 {
		policy.InitialInterval = DefaultRetryInterval
	}
	if policy.BackoffCoefficient == 0 {
		policy.BackoffCoefficient = DefaultRetryBackoff
	}
	if policy.MaximumInterval == 0 {
		policy.MaximumInterval = DefaultRetryMaxInterval
	}
	if policy.MaximumAttempts == 0 {
		policy.MaximumAttempts = DefaultMaxAttempts
	}

	return policy
}

func (c CommonRetryPolicy) Validate() error {
	if c.MaxAttempts < 0 {
		return fmt.Errorf("maximum attempts must not be negative")
	}

	if c.RetryInterval < 0 {
		return fmt.Errorf("retry interval must not be negative")
	}

	if c.RetryMaxInterval < 0 {
		return fmt.Errorf("maximum retry interval must not be negative")
	}

	policy := c.RetryPolicy()

	if math.IsNaN(policy.BackoffCoefficient) ||
		math.IsInf(policy.BackoffCoefficient, 0) ||
		policy.BackoffCoefficient < 1 {
		return fmt.Errorf("retry backoff must be a finite number greater than or equal to one")
	}

	if policy.MaximumInterval < policy.InitialInterval {
		return fmt.Errorf("maximum retry interval must not be less than the initial retry interval")
	}

	return nil
}

type CommonTimeout struct {
	HeartbeatTimeout time.Duration `json:"heartbeatTimeout,omitempty"`
	LockTimeout      time.Duration `json:"lockTimeout,omitempty"`
	Timeout          time.Duration `json:"timeout,omitempty"`
}

func (c CommonTimeout) GetHeartbeatTimeout() time.Duration {
	if c.HeartbeatTimeout == 0 {
		return DefaultHeartbeatTimeout
	}
	return c.HeartbeatTimeout
}

func (c CommonTimeout) GetTimeout() time.Duration {
	if c.Timeout == 0 {
		return DefaultActivityTimeout
	}
	return c.Timeout
}

func (c CommonTimeout) Validate() error {
	if c.HeartbeatTimeout < 0 {
		return fmt.Errorf("heartbeat timeout must not be negative")
	}

	if c.LockTimeout < 0 {
		return fmt.Errorf("lock timeout must not be negative")
	}

	if c.Timeout < 0 {
		return fmt.Errorf("timeout must not be negative")
	}

	return nil
}
