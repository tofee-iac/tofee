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

package activities

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tofee-iac/tofee/pkg/tofu"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/interceptor"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"
)

type activityTestInterceptor struct {
	interceptor.WorkerInterceptorBase
	temporalClient   client.Client
	attempt          int32
	beats            chan struct{}
	heartbeatTimeout time.Duration
}
type activityTestInbound struct {
	interceptor.ActivityInboundInterceptorBase
	settings *activityTestInterceptor
}
type activityTestOutbound[T client.Client] struct {
	interceptor.ActivityOutboundInterceptorBase
	settings       *activityTestInterceptor
	temporalClient T
}

const (
	testActivityWorkspaceID = "workspace:test"
	testActivityPlanID      = "plan:test"
	testActivityRunID       = "run"
)

func (i *activityTestInterceptor) InterceptActivity(_ context.Context,
	next interceptor.ActivityInboundInterceptor,
) interceptor.ActivityInboundInterceptor {
	return &activityTestInbound{Next: next, settings: i}
}

func (i *activityTestInbound) Init(next interceptor.ActivityOutboundInterceptor) error {
	return i.Next.Init(newActivityTestOutbound(next, i.settings, activity.GetClient))
}

func (i *activityTestOutbound[T]) GetClient(context.Context) T {
	return i.temporalClient
}

func (i *activityTestOutbound[T]) GetInfo(ctx context.Context) activity.Info {
	info := i.Next.GetInfo(ctx)
	if i.settings.attempt > 0 {
		info.Attempt = i.settings.attempt
	}
	if i.settings.heartbeatTimeout > 0 {
		info.HeartbeatTimeout = i.settings.heartbeatTimeout
	}
	return info
}

func (i *activityTestOutbound[T]) RecordHeartbeat(ctx context.Context, details ...any) {
	if i.settings.beats != nil {
		select {
		case i.settings.beats <- struct{}{}:
		default:
		}
	}
	i.Next.RecordHeartbeat(ctx, details...)
}

// Infer the SDK getter's client type without importing its internal package.
func newActivityTestOutbound[T client.Client](next interceptor.ActivityOutboundInterceptor, settings *activityTestInterceptor,
	_ func(context.Context) T,
) interceptor.ActivityOutboundInterceptor {
	var c T
	if settings.temporalClient != nil {
		c = settings.temporalClient.(T)
	}
	return any(&activityTestOutbound[T]{
		Next:     next,
		settings: settings, temporalClient: c,
	}).(interceptor.ActivityOutboundInterceptor)
}

func activityEnvironment(c client.Client, attempt int32) *testsuite.TestActivityEnvironment {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	env.SetWorkerOptions(worker.Options{Interceptors: []interceptor.WorkerInterceptor{
		&activityTestInterceptor{temporalClient: c, attempt: attempt},
	}})
	return env
}

func TestActivityHeartbeats(t *testing.T) {
	for _, tt := range []struct {
		name    string
		timeout time.Duration
		ticks   int
	}{
		{"initial heartbeat", time.Minute, 1}, {"short timeout continues beating", 2 * time.Millisecond, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestActivityEnvironment()
			beats := make(chan struct{}, 16)
			env.SetWorkerOptions(worker.Options{Interceptors: []interceptor.WorkerInterceptor{&activityTestInterceptor{
				beats:            beats,
				heartbeatTimeout: tt.timeout,
			}}})
			run := func(ctx context.Context) error {
				stop := (&Activities{}).startHeartbeat(ctx)
				defer stop()
				for range tt.ticks {
					select {
					case <-beats:
					case <-time.After(time.Second):
						return context.DeadlineExceeded
					}
				}
				return nil
			}
			env.RegisterActivity(run)
			_, err := env.ExecuteActivity(run)
			assert.NoError(t, err)
		})
	}
}

func TestActivityDirectories(t *testing.T) {
	for _, tt := range []struct {
		name, address string
		invalid       bool
	}{
		{"provider cache", "http://backend", false}, {"missing backend", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			instance, err := NewActivities(tt.address, dir)
			if tt.invalid {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.True(t, filepath.IsAbs(instance.tmpDir))
			assert.DirExists(t, filepath.Join(instance.tmpDir, "providers"))
		})
	}
}

func activityCommandFixture(t *testing.T, output, exitCode string) *Activities {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell executable fixture requires Unix")
	}
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$3" = "show" ]; then
 printf '%s\n' '{"format_version":"1.0","resource_changes":[]}'
 exit 0
fi
previous=''
for arg in "$@"; do
 if [ "$previous" = '-out' ]; then printf 'binary plan' > "$arg"; fi
 previous="$arg"
done
printf '%s\n' "$TOFEE_ACTIVITY_STDOUT"
exit "$TOFEE_ACTIVITY_EXIT"
`
	path := filepath.Join(bin, "tofu")
	require.NoError(t, os.WriteFile(path, []byte(script), 0o600))
	require.NoError(t, os.Chmod(path, 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TOFEE_ACTIVITY_STDOUT", output)
	t.Setenv("TOFEE_ACTIVITY_EXIT", exitCode)
	tf, err := tofu.New("http://backend", "")
	require.NoError(t, err)
	return &Activities{tf: tf}
}
