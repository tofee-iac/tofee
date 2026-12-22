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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testProcessFlag = "TOFEE_TEST_PROCESS"

const testShowCommand = "show"

type commandRecord struct {
	Args        []string
	Environment map[string]string
}

// A copy of the test executable stands in for tofu; no provider or infrastructure is contacted.
func TestMain(m *testing.M) {
	if os.Getenv(testProcessFlag) != "1" {
		os.Exit(m.Run())
	}
	record := commandRecord{Args: os.Args[1:], Environment: map[string]string{}}
	for _, key := range []string{
		"TF_DATA_DIR", "TF_HTTP_ADDRESS", "TF_HTTP_LOCK_ADDRESS", "TF_HTTP_UNLOCK_ADDRESS",
		"TF_PLUGIN_CACHE_DIR", "TF_VAR_name", "TF_VAR_worker_only", "TF_VAR_workspace",
	} {
		record.Environment[key] = os.Getenv(key)
	}
	data, err := json.Marshal(record)
	if err != nil {
		os.Exit(90)
	}
	directory, err := os.OpenRoot(os.Getenv("TOFEE_TEST_RECORD_DIR"))
	if err != nil {
		os.Exit(91)
	}
	file, err := directory.OpenFile("record.json", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		os.Exit(91)
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		os.Exit(91)
	}
	if err := file.Close(); err != nil {
		os.Exit(91)
	}
	if err := directory.Close(); err != nil {
		os.Exit(91)
	}
	if len(record.Args) > 2 && record.Args[2] == testShowCommand {
		fmt.Print(os.Getenv("TOFEE_TEST_SHOW"))
		os.Exit(0)
	}
	for index, arg := range record.Args {
		if arg == "-out" && index+1 < len(record.Args) {
			if err := os.WriteFile(record.Args[index+1], []byte("binary plan"), 0o600); err != nil {
				os.Exit(92)
			}
		}
	}
	fmt.Print(os.Getenv("TOFEE_TEST_STDOUT"))
	fmt.Fprint(os.Stderr, os.Getenv("TOFEE_TEST_STDERR"))
	code, _ := strconv.Atoi(os.Getenv("TOFEE_TEST_EXIT"))
	os.Exit(code)
}

func fakeTofu(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	executable, err := os.Executable()
	require.NoError(t, err)
	if err := os.Symlink(executable, filepath.Join(bin, "tofu")); err != nil {
		t.Skipf("executable symlinks unavailable: %v", err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(testProcessFlag, "1")
	path := filepath.Join(t.TempDir(), "record.json")
	t.Setenv("TOFEE_TEST_RECORD_DIR", filepath.Dir(path))
	t.Setenv("TOFEE_TEST_STDOUT", "")
	t.Setenv("TOFEE_TEST_STDERR", "")
	t.Setenv("TOFEE_TEST_EXIT", "0")
	return path
}

func readCommandRecord(t *testing.T, path string) (args []string, environment map[string]string) {
	t.Helper()
	records := readCommandRecords(t, path)
	last := records[len(records)-1]
	return last.Args, last.Environment
}

func readCommandRecords(t *testing.T, path string) []commandRecord {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	decoder := json.NewDecoder(bytes.NewReader(data))
	var records []commandRecord
	for {
		var record commandRecord
		err := decoder.Decode(&record)
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		records = append(records, record)
	}
	require.NotEmpty(t, records)
	return records
}

func TestTofuCommandEnvironmentAndOutput(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		environment            map[string]string
		workerName, workerOnly string
	}{
		{"recorded environment replaces worker", map[string]string{testVariableName: "client"}, "client", ""},
		{"empty recorded environment removes worker values", map[string]string{}, "", ""},
		{"nil environment inherits worker", nil, "worker", "worker value"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := fakeTofu(t)
			t.Setenv("TF_DATA_DIR", "/client/data")
			t.Setenv("TF_VAR_name", "worker")
			t.Setenv("TF_VAR_worker_only", "worker value")
			t.Setenv("TF_VAR_workspace", "incorrect")
			t.Setenv("TOFEE_TEST_STDOUT", "progress\n")
			t.Setenv("TOFEE_TEST_STDERR", "diagnostic\n")
			adapter, err := New("http://127.0.0.1:1234", "/shared/providers")
			require.NoError(t, err)
			adapter = adapter.WithVariableEnvironment(tt.environment)
			var stdout, stderr bytes.Buffer
			output, err := adapter.tofuCmd(t.Context(), "staging", &stdout, &stderr, "version")
			require.NoError(t, err)
			assert.Equal(t, "progress\n", output.Stdout.String())
			assert.Equal(t, output.Stdout.String(), stdout.String())
			assert.Equal(t, "diagnostic\n", output.Stderr.String())
			assert.Equal(t, output.Stderr.String(), stderr.String())
			_, environment := readCommandRecord(t, record)
			assert.Equal(t, DataDirectory, environment["TF_DATA_DIR"])
			for _, key := range []string{"TF_HTTP_ADDRESS", "TF_HTTP_LOCK_ADDRESS", "TF_HTTP_UNLOCK_ADDRESS"} {
				assert.Equal(t, "http://127.0.0.1:1234/state/staging", environment[key])
			}
			assert.Equal(t, "/shared/providers", environment["TF_PLUGIN_CACHE_DIR"])
			assert.Equal(t, "staging", environment["TF_VAR_workspace"])
			assert.Equal(t, tt.workerName, environment["TF_VAR_name"])
			assert.Equal(t, tt.workerOnly, environment["TF_VAR_worker_only"])
		})
	}
}

func TestPlanDetailedExitCodes(t *testing.T) {
	for _, tt := range []struct {
		name, code, stdout string
		changes, failed    bool
	}{
		{"no changes", "0", `{"type":"change_summary","changes":{"add":0,"change":0,"remove":0}}`, false, false},
		{"output only changes", "2", `{"type":"outputs","outputs":{"name":{"action":"update"}}}`, true, false},
		{
			"invalid configuration", "1", `{"type":"diagnostic","diagnostic":{"severity":"error","summary":"Invalid resource type"}}`,
			false, true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fakeTofu(t)
			t.Setenv("TOFEE_TEST_EXIT", tt.code)
			t.Setenv("TOFEE_TEST_STDOUT", tt.stdout)
			t.Setenv("TOFEE_TEST_SHOW", `{"format_version":"1.0","resource_changes":[]}`)
			adapter, err := New("http://backend", "")
			require.NoError(t, err)
			dir := t.TempDir()
			var streamed bytes.Buffer
			result, err := adapter.Plan(t.Context(), "default", dir, dir, false, false, nil, nil, 0, &streamed, nil)
			require.NotNil(t, result)
			assert.Equal(t, tt.failed, err != nil)
			assert.Equal(t, tt.changes, result.HasChanges)
			assert.NotEmpty(t, result.Events)
			if tt.failed {
				assert.ErrorIs(t, err, ErrInvalidConfiguration)
			} else {
				assert.Equal(t, []byte("binary plan"), result.Plan)
				assert.JSONEq(t, os.Getenv("TOFEE_TEST_SHOW"), string(result.Details))
				assert.NotContains(t, streamed.String(), "format_version")
			}
		})
	}
}

func TestApplySavedPlanAndPartialFailure(t *testing.T) {
	for _, tt := range []struct {
		name                    string
		saved, destroy, failure bool
	}{
		{name: "fresh apply"},
		{name: "saved plan", saved: true},
		{name: "destroy", destroy: true},
		{name: "partial failure", saved: true, failure: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := fakeTofu(t)
			dir := t.TempDir()
			plan := ""
			if tt.saved {
				plan = filepath.Join(dir, PlanFile)
			}
			stdout := `{"type":"apply_complete","hook":{"resource":{"addr":"aws_s3_bucket.example"},"action":"create"}}`
			if tt.failure {
				stdout += "\n" + `{"type":"diagnostic","diagnostic":{"severity":"error","summary":"Provider unavailable"}}`
				t.Setenv("TOFEE_TEST_EXIT", "1")
			}
			t.Setenv("TOFEE_TEST_STDOUT", stdout)
			adapter, err := New("http://backend", "")
			require.NoError(t, err)
			events, err := adapter.Apply(t.Context(), "default", dir, plan, tt.destroy, nil, 3*time.Second, nil, nil)
			assert.Equal(t, tt.failure, err != nil)
			require.NotEmpty(t, events)
			assert.Equal(t, MessageApplyComplete, events[0].Type)
			if tt.failure {
				assert.Len(t, events.ErrorDiagnostics(), 1)
			}
			args, _ := readCommandRecord(t, record)
			assert.Contains(t, args, "-lock-timeout=3s")
			if tt.saved {
				assert.NotContains(t, args, FlagAutoApprove)
				assert.Equal(t, plan, args[len(args)-1])
			} else {
				assert.Contains(t, args, FlagAutoApprove)
			}
			if tt.destroy {
				assert.Contains(t, args, "-destroy")
			}
		})
	}
}

func TestPlanCommandArguments(t *testing.T) {
	for _, tt := range []struct {
		name                 string
		destroy, refreshOnly bool
		replace              []string
		variables            VariableInputs
		modeArgs             []string
	}{
		{name: "normal plan"},
		{name: "destroy plan", destroy: true, modeArgs: []string{"-destroy"}},
		{name: "refresh-only plan", refreshOnly: true, modeArgs: []string{"-refresh-only"}},
		{
			name: "repeated replacements", replace: []string{"terraform_data.first", "terraform_data.second"},
			modeArgs: []string{"-replace=terraform_data.first", "-replace=terraform_data.second"},
		},
		{name: "ordered variable inputs", variables: VariableInputs{
			{Value: "size=large"}, {FileName: "settings.tfvars", Contents: []byte(`size = "small"`)}, {Value: "size=final"},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := fakeTofu(t)
			t.Setenv("TOFEE_TEST_STDOUT", `{"type":"change_summary"}`)
			t.Setenv("TOFEE_TEST_SHOW", `{"format_version":"1.0","resource_changes":[]}`)
			adapter, err := New("http://backend", "")
			require.NoError(t, err)
			dir := t.TempDir()
			_, err = adapter.Plan(t.Context(), "test", dir, dir, tt.destroy, tt.refreshOnly,
				tt.replace, tt.variables, 13*time.Second, nil, nil)
			require.NoError(t, err)
			records := readCommandRecords(t, record)
			require.Len(t, records, 2)
			planFile := filepath.Join(dir, PlanFile)
			want := []string{FlagChdir, dir, OperationPlan, FlagJSON, "-detailed-exitcode", "-out", planFile, "-lock-timeout=13s"}
			want = append(want, tt.modeArgs...)
			var variableArgs []string
			if len(tt.variables) > 0 {
				variableFile := filepath.Join(dir, DataDirectory, VariableInputDirectory, "1.tfvars")
				variableArgs = []string{FlagVar, "size=large", FlagVarFile, variableFile, FlagVar, "size=final"}
				contents, readErr := os.ReadFile(variableFile)
				require.NoError(t, readErr)
				assert.Equal(t, []byte(`size = "small"`), contents)
			}
			want = append(want, variableArgs...)
			assert.Equal(t, want, records[0].Args)
			showArgs := append([]string{FlagChdir, dir, testShowCommand, FlagJSON}, variableArgs...)
			assert.Equal(t, append(showArgs, planFile), records[1].Args)
		})
	}
}
