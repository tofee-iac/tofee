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

	"github.com/tofee-iac/tofee/pkg/tofu"
)

type SnapshotInput struct {
	Dir string `json:"directory"`
}

func (a *Activities) Snapshot(ctx context.Context, input *SnapshotInput) ([]byte, error) {
	stopHeartbeat := a.startHeartbeat(ctx)
	defer stopHeartbeat()

	var output bytes.Buffer

	compressed, err := gzip.NewWriterLevel(&output, gzip.BestCompression)
	if err != nil {
		return nil, fmt.Errorf("create snapshot compressor: %w", err)
	}

	archive := tar.NewWriter(compressed)

	walkErr := filepath.WalkDir(input.Dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		name, err := filepath.Rel(input.Dir, path)
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}

		if a.excludeSnapshotEntry(name, entry) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		return a.writeSnapshotEntry(archive, path, name, entry)
	})

	// Finalise tar before gzip, including when walking fails.
	tarErr := archive.Close()
	gzipErr := compressed.Close()

	if err := errors.Join(walkErr, tarErr, gzipErr); err != nil {
		return nil, fmt.Errorf("create configuration snapshot: %w", err)
	}

	return output.Bytes(), nil
}

func (a *Activities) excludeSnapshotEntry(name string, entry fs.DirEntry) bool {
	if entry.IsDir() {
		switch entry.Name() {
		case tofu.DataDirectory, ".git", ".tofee":
			return true
		}

		return false
	}

	if strings.HasPrefix(entry.Name(), tofu.StateFile) ||
		entry.Name() == tofu.StateLockFile ||
		entry.Name() == tofu.ErroredStateFile {
		return true
	}

	return name == tofu.PlanFile
}

func (a *Activities) writeSnapshotEntry(archive *tar.Writer, path, name string, entry fs.DirEntry) error {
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
