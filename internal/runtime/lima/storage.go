// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/realpath"
)

// storageDirs are what the storage directory holds (Env): the Machines'
// disks and the image cache.
var storageDirs = []string{"lima", "images"}

// MoveStorage moves the Machines' disks and the image cache from one storage
// directory to another and points Lima at the new one. No Machine may run:
// the caller checks; this waits for every operation on a Machine to finish
// and holds off new ones meanwhile.
func (r *Runtime) MoveStorage(_ context.Context, from, to string) error {
	r.storage.Lock()
	defer r.storage.Unlock()
	if err := moveStorage(from, to); err != nil {
		return err
	}
	for name, value := range Env(to) {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return nil
}

// moveStorage moves from's lima/ and images/ into to, by renaming them where
// it can (the same drive) and otherwise by copying and then removing them. It
// never moves over what to already holds, nor into from itself, as links
// lead (*domain.StorageMoveError).
func moveStorage(from, to string) error {
	fromPath, err := domain.ParseHostPath(from)
	if err != nil {
		return err
	}
	toPath, err := domain.ParseHostPath(to)
	if err != nil {
		return err
	}
	if err := domain.CheckStorageMove(fromPath, toPath, realpath.Resolve); err != nil {
		return err
	}
	for _, name := range storageDirs {
		if _, err := os.Stat(filepath.Join(to, name)); err == nil {
			return &domain.StorageMoveError{
				Reason: domain.StorageMoveOccupied, Storage: fromPath, Target: toPath, Occupied: toPath.Join(name),
			}
		}
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	for _, name := range storageDirs {
		src, dst := filepath.Join(from, name), filepath.Join(to, name)
		if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.Rename(src, dst); err == nil {
			continue
		}
		// Another drive.
		if err := copyTree(src, dst); err != nil {
			_ = os.RemoveAll(dst)
			return fmt.Errorf("copying %s to %s: %w", src, dst, err)
		}
		if err := os.RemoveAll(src); err != nil {
			return fmt.Errorf("%s is copied to %s, but removing it failed: %w", src, dst, err)
		}
	}
	return nil
}

// copyTree copies the directory from to to: directories, regular files and
// symbolic links. Anything else (a socket left by a stopped Machine) is not
// worth keeping.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch mode := info.Mode(); {
		case mode.IsDir():
			return os.MkdirAll(dst, mode.Perm()|0o700)
		case mode&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(target, dst)
		case mode.IsRegular():
			return copyFile(path, dst, mode.Perm())
		default:
			return nil
		}
	})
}

func copyFile(from, to string, perm fs.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
