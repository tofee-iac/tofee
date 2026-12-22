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

package tofu

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	testTransientDiagnostic = "Connection timed out"
	testSuccessCase         = "success"
	testImmediateLockFlag   = "-lock-timeout=0s"
	testTokenName           = "token"
)

const testTransientCase = "transient failure"

func mutationFixture(t *testing.T, summary string) (adapter *Tofu, directory, recordPath string) {
	t.Helper()
	record := fakeTofu(t)
	event := UIEvent{Type: MessageApplyComplete}
	if summary != "" {
		event = diagnosticEvent(t, Diagnostic{Severity: DiagnosticSeverityError, Summary: summary})
		t.Setenv("TOFEE_TEST_EXIT", "1")
	}
	data, err := json.Marshal(event)
	require.NoError(t, err)
	t.Setenv("TOFEE_TEST_STDOUT", string(data))
	adapter, err = New("http://backend", "")
	require.NoError(t, err)
	return adapter, t.TempDir(), record
}
