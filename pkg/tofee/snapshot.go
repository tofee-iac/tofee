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
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v6/plumbing/format/gitignore"
	"github.com/tofee-iac/tofee/pkg/tofu"
)

func CreateSnapshot(ctx context.Context, dir string) ([]byte, error) {
	return createSnapshot(ctx, dir, nil)
}

func CreateClientSnapshot(ctx context.Context, dir string) ([]byte, error) {
	contents, err := os.ReadFile(filepath.Join(dir, SnapshotIgnoreFileName))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", SnapshotIgnoreFileName, err)
	}

	var patterns []gitignore.Pattern
	for line := range strings.SplitSeq(string(contents), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		patterns = append(patterns, gitignore.ParsePattern(line, nil))
	}

	return createSnapshot(ctx, dir, gitignore.NewMatcher(patterns))
}

func createSnapshot(ctx context.Context, dir string, matcher gitignore.Matcher) ([]byte, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve snapshot directory: %w", err)
	}

	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("read snapshot directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("snapshot source is not a directory: %s", dir)
	}

	var output bytes.Buffer

	compressed, err := gzip.NewWriterLevel(&output, gzip.BestCompression)
	if err != nil {
		return nil, fmt.Errorf("create snapshot compressor: %w", err)
	}

	archive := tar.NewWriter(compressed)

	walkErr := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}

		if excludeSnapshotEntry(name, entry) ||
			(matcher != nil && matcher.Match(
				strings.Split(filepath.ToSlash(name), "/"),
				entry.IsDir(),
			)) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		return writeSnapshotEntry(archive, path, name, entry)
	})

	// Finalise tar before gzip, including when walking fails.
	tarErr := archive.Close()
	gzipErr := compressed.Close()

	if err := errors.Join(walkErr, tarErr, gzipErr); err != nil {
		return nil, fmt.Errorf("create configuration snapshot: %w", err)
	}

	return output.Bytes(), nil
}

func RestoreSnapshot(ctx context.Context, dir string, snapshot []byte) (retErr error) {
	compressed, err := gzip.NewReader(bytes.NewReader(snapshot))
	if err != nil {
		return fmt.Errorf("open snapshot archive: %w", err)
	}
	defer func() {
		retErr = errors.Join(retErr, compressed.Close())
	}()

	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open snapshot directory: %w", err)
	}
	defer func() {
		retErr = errors.Join(retErr, root.Close())
	}()

	archive := tar.NewReader(compressed)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read snapshot entry: %w", err)
		}

		if err := restoreSnapshotEntry(root, archive, header); err != nil {
			return fmt.Errorf("restore %q: %w", header.Name, err)
		}
	}

	const maxSnapshotTrailer = 1 << 20 // 1 MiB of trailing decompressed data.
	_, err = io.CopyN(io.Discard, compressed, maxSnapshotTrailer+1)
	if err == nil {
		return fmt.Errorf("snapshot contains excessive trailing data")
	}
	if !errors.Is(err, io.EOF) {
		return fmt.Errorf("verify snapshot archive: %w", err)
	}

	return nil
}

func excludeSnapshotEntry(name string, entry fs.DirEntry) bool {
	if entry.IsDir() {
		switch entry.Name() {
		case tofu.DataDirectory, tofu.StateDirectory, ".git", ".tofee":
			return true
		}

		return false
	}

	if strings.HasPrefix(entry.Name(), tofu.StateFile) ||
		entry.Name() == SnapshotIgnoreFileName ||
		entry.Name() == tofu.StateLockFile ||
		entry.Name() == tofu.ErroredStateFile {
		return true
	}

	return name == tofu.PlanFile
}

func restoreSnapshotEntry(root *os.Root, archive *tar.Reader, header *tar.Header) error {
	name, err := filepath.Localize(strings.TrimSuffix(header.Name, "/"))
	if err != nil || !filepath.IsLocal(name) {
		return fmt.Errorf("invalid snapshot path: %q", header.Name)
	}

	if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}

	switch header.Typeflag {
	case tar.TypeDir:
		return root.MkdirAll(name, 0o700)

	case tar.TypeReg:
		file, err := root.OpenFile(
			name,
			os.O_CREATE|os.O_EXCL|os.O_WRONLY,
			fs.FileMode(header.Mode&0o777).Perm(),
		)
		if err != nil {
			return err
		}

		_, copyErr := io.Copy(file, archive)
		closeErr := file.Close()

		return errors.Join(copyErr, closeErr)

	case tar.TypeSymlink:
		link := filepath.FromSlash(header.Linkname)
		target := filepath.Join(filepath.Dir(name), link)

		if header.Linkname == "" ||
			filepath.IsAbs(link) ||
			!filepath.IsLocal(target) {
			return fmt.Errorf("symlink points outside snapshot: %q", header.Linkname)
		}

		return root.Symlink(link, name)

	default:
		return fmt.Errorf("unsupported snapshot entry type: %d", header.Typeflag)
	}
}

func writeSnapshotEntry(archive *tar.Writer, path, name string, entry fs.DirEntry) error {
	info, err := entry.Info()
	if err != nil {
		return err
	}

	var link string
	if info.Mode()&os.ModeSymlink != 0 {
		link, err = os.Readlink(path)
		if err != nil {
			return err
		}
	}

	if !info.IsDir() && !info.Mode().IsRegular() &&
		info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("unsupported snapshot file: %s", name)
	}

	header, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}

	header.Name = filepath.ToSlash(name)

	if err := archive.WriteHeader(header); err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return nil
	}

	file, err := os.Open(path)
	if err != nil {
		return err
	}

	_, copyErr := io.Copy(archive, file)
	closeErr := file.Close()

	return errors.Join(copyErr, closeErr)
}
