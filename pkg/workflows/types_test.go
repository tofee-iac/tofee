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
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCommonOptions(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		input CommonInput
		valid bool
	}{
		{"defaults", CommonInput{Snapshot: []byte("snapshot")}, true},
		{"missing snapshot", CommonInput{}, false},
		{"negative timeout", CommonInput{Snapshot: []byte("snapshot"), Timeout: -time.Second}, false},
		{"negative heartbeat", CommonInput{
			Snapshot:         []byte("snapshot"),
			HeartbeatTimeout: -time.Second,
		}, false},
		{"negative lock timeout", CommonInput{Snapshot: []byte("snapshot"), LockTimeout: -time.Second}, false},
		{"negative attempts", CommonInput{Snapshot: []byte("snapshot"), MaxAttempts: -1}, false},
		{"invalid backoff", CommonInput{Snapshot: []byte("snapshot"), RetryBackoff: 0.5}, false},
		{"NaN backoff", CommonInput{Snapshot: []byte("snapshot"), RetryBackoff: math.NaN()}, false},
		{"infinite backoff", CommonInput{
			Snapshot:     []byte("snapshot"),
			RetryBackoff: math.Inf(1),
		}, false},
		{"inverted intervals", CommonInput{
			Snapshot:      []byte("snapshot"),
			RetryInterval: time.Minute, RetryMaxInterval: time.Second,
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.Equal(t, tt.valid, tt.input.Validate() == nil) })
	}
}

func TestTimeoutAndRetryDefaults(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name               string
		timeouts           CommonTimeout
		retry              CommonRetryPolicy
		timeout, heartbeat time.Duration
		attempts           int32
	}{
		{name: "defaults", timeout: DefaultActivityTimeout, heartbeat: DefaultHeartbeatTimeout, attempts: DefaultMaxAttempts},
		{
			"explicit",
			CommonTimeout{Timeout: 2 * time.Minute, HeartbeatTimeout: 20 * time.Second},
			CommonRetryPolicy{MaxAttempts: 1},
			2 * time.Minute, 20 * time.Second, 1,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.timeout, tt.timeouts.GetTimeout())
			assert.Equal(t, tt.heartbeat, tt.timeouts.GetHeartbeatTimeout())
			policy := tt.retry.RetryPolicy()
			assert.Equal(t, tt.attempts, policy.MaximumAttempts)
			assert.Equal(t, DefaultRetryInterval, policy.InitialInterval)
			assert.Equal(t, DefaultRetryMaxInterval, policy.MaximumInterval)
			assert.Equal(t, DefaultRetryBackoff, policy.BackoffCoefficient)
		})
	}
}

func TestPlanInputValidation(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		input PlanInput
		valid bool
	}{
		{"fresh snapshot", PlanInput{Snapshot: []byte("source")}, true},
		{"fresh missing snapshot", PlanInput{}, false},
		{"destroy uses stored snapshot", PlanInput{Destroy: true}, true},
		{"refresh uses stored snapshot", PlanInput{RefreshOnly: true}, true},
		{"repeated replacements", PlanInput{
			Snapshot: []byte("source"),
			Replace:  []string{testReplacementAddress, "c.d"},
		}, true},
		{"empty replacement", PlanInput{Snapshot: []byte("source"), Replace: []string{""}}, false},
		{"destroy with replace", PlanInput{Destroy: true, Replace: []string{testReplacementAddress}}, false},
		{"refresh with destroy", PlanInput{RefreshOnly: true, Destroy: true}, false},
		{"refresh with replace", PlanInput{RefreshOnly: true, Replace: []string{testReplacementAddress}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); assert.Equal(t, tt.valid, tt.input.Validate() == nil) })
	}
}
