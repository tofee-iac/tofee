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
)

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
