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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testMainFile = "main.tf"
)

func writeTestFile(t *testing.T, root, name, contents string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
}

func snapshotFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	directory, err := os.OpenRoot(root)
	require.NoError(t, err)
	defer func() { assert.NoError(t, directory.Close()) }()
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := directory.ReadFile(name)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(name)] = string(data)
		return nil
	}))
	return files
}

func TestSnapshotRoundTrip(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		client bool
		ignore string
		extra  map[string]string
	}{
		{name: "worker snapshot"},
		{name: "client without ignore file", client: true},
		{
			name: "client ignore and negation", client: true,
			ignore: "# upload policy\r\n*.log\r\n!keep.log\r\nprivate/\r\n!.terraform/\r\n!terraform.tfstate\r\n",
			extra:  map[string]string{"debug.log": "excluded", "keep.log": "included", "private/token": "excluded"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			source := t.TempDir()
			want := map[string]string{
				testMainFile: "configuration", ".terraform.lock.hcl": "provider selections",
				"modules/network/main.tf": "local module", "settings.auto.tfvars": "enabled = true", "templates/script.tpl": "template",
				"empty.txt": "",
			}
			for name, content := range want {
				writeTestFile(t, source, name, content)
			}
			for _, name := range []string{
				".terraform/provider", ".git/config", ".tofee/workspace", "terraform.tfstate",
				"terraform.tfstate.backup", ".terraform.tfstate.lock.info", "errored.tfstate", "tofee.tfplan",
			} {
				writeTestFile(t, source, name, "excluded")
			}
			for name, content := range tt.extra {
				writeTestFile(t, source, name, content)
			}
			if tt.ignore != "" {
				writeTestFile(t, source, SnapshotIgnoreFileName, tt.ignore)
				want["keep.log"] = "included"
			}
			capture := CreateSnapshot
			if tt.client {
				capture = CreateClientSnapshot
			}
			data, err := capture(t.Context(), source)
			require.NoError(t, err)
			target := t.TempDir()
			require.NoError(t, RestoreSnapshot(t.Context(), target, data))
			assert.Equal(t, want, snapshotFiles(t, target))
		})
	}
}

func testArchive(t *testing.T, headers ...*tar.Header) []byte {
	t.Helper()
	var data bytes.Buffer
	compressed := gzip.NewWriter(&data)
	archive := tar.NewWriter(compressed)
	for _, header := range headers {
		require.NoError(t, archive.WriteHeader(header))
	}
	require.NoError(t, archive.Close())
	require.NoError(t, compressed.Close())
	return data.Bytes()
}

func TestRestoreSnapshotRejectsUnsafeEntries(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		header *tar.Header
	}{
		{"parent traversal", &tar.Header{Name: "../escape", Typeflag: tar.TypeReg, Mode: 0o600}},
		{"absolute path", &tar.Header{Name: "/absolute", Typeflag: tar.TypeReg, Mode: 0o600}},
		{"escaping symlink", &tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "../outside"}},
		{"absolute symlink", &tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/outside"}},
		{"hard link", &tar.Header{Name: "hardlink", Typeflag: tar.TypeLink, Linkname: testMainFile}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Error(t, RestoreSnapshot(t.Context(), t.TempDir(), testArchive(t, tt.header)))
		})
	}
}

func TestSnapshotErrors(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		run       func(*testing.T) error
		cancelled bool
	}{
		{"cancelled capture", func(t *testing.T) error {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			_, err := CreateSnapshot(ctx, t.TempDir())
			return err
		}, true},
		{"file source", func(t *testing.T) error {
			dir := t.TempDir()
			writeTestFile(t, dir, "file", "data")
			_, err := CreateSnapshot(t.Context(), filepath.Join(dir, "file"))
			return err
		}, false},
		{"invalid gzip", func(t *testing.T) error { return RestoreSnapshot(t.Context(), t.TempDir(), []byte("not gzip")) }, false},
		{"truncated gzip", func(t *testing.T) error {
			data := testArchive(t)
			return RestoreSnapshot(t.Context(), t.TempDir(), data[:len(data)-4])
		}, false},
		{"cancelled restoration", func(t *testing.T) error {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			return RestoreSnapshot(ctx, t.TempDir(), testArchive(t))
		}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.run(t)
			assert.Error(t, err)
			if tt.cancelled {
				assert.ErrorIs(t, err, context.Canceled)
			}
		})
	}
}

func TestSnapshotRestoresSymlinks(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, target string }{
		{"root link", "modules/main.tf"},
		{"nested link", "../modules/main.tf"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			source := t.TempDir()
			writeTestFile(t, source, "modules/main.tf", "module content")
			link := testMainFile
			if tt.name == "nested link" {
				link = "links/main.tf"
				require.NoError(t, os.Mkdir(filepath.Join(source, "links"), 0o700))
			}
			if err := os.Symlink(tt.target, filepath.Join(source, link)); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			data, err := CreateSnapshot(t.Context(), source)
			require.NoError(t, err)
			target := t.TempDir()
			require.NoError(t, RestoreSnapshot(t.Context(), target, data))
			actual, err := os.Readlink(filepath.Join(target, link))
			require.NoError(t, err)
			assert.Equal(t, tt.target, actual)
		})
	}
}
