// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/realpath"
)

// measureTimeout is how long a plan measures before it gives up on the
// size.
const measureTimeout = 10 * time.Second

// storageDisks is how a storage move looks at the disks: tests replace
// them to play another disk.
type storageDisks struct {
	rename  func(from, to string) error
	free    func(dir string) (uint64, error)
	measure time.Duration
}

func systemDisks() storageDisks {
	return storageDisks{rename: os.Rename, free: freeSpace, measure: measureTimeout}
}

// PlanStorageMove says what MoveStorage would do, without doing it.
func (r *Runtime) PlanStorageMove(ctx context.Context, from, to string) (app.StorageMovePlan, error) {
	return systemDisks().plan(ctx, from, to)
}

// plan says what moving the storage from from to to would do: whether it
// is renamed (the same disk) or copied, and then how much is copied. It
// refuses to where the storage already is, inside it, holding a storage,
// not writable, or without the space for the copy
// (*domain.StorageMoveError). Measuring the copy gives up on what it cannot
// read and after a while, leaving the size unknown.
func (d storageDisks) plan(ctx context.Context, from, to string) (app.StorageMovePlan, error) {
	fromPath, err := domain.ParseHostPath(from)
	if err != nil {
		return app.StorageMovePlan{}, err
	}
	toPath, err := domain.ParseHostPath(to)
	if err != nil {
		return app.StorageMovePlan{}, err
	}
	// The folder is created on the move: what holds it now is written to.
	parent, err := checkTarget(fromPath, toPath)
	if err != nil {
		return app.StorageMovePlan{}, err
	}
	var plan app.StorageMovePlan
	plan.SameDisk = d.renames(from, parent)
	if plan.SameDisk {
		return plan, nil
	}
	mctx, cancel := context.WithTimeout(ctx, d.measure)
	defer cancel()
	plan.Size, plan.Measured = measure(mctx, from)
	if err := ctx.Err(); err != nil {
		return app.StorageMovePlan{}, err
	}
	if !plan.Measured {
		plan.Size = 0
		return plan, nil
	}
	// A size is never negative.
	if free, err := d.free(parent); err == nil && uint64(plan.Size) > free {
		return app.StorageMovePlan{}, &domain.StorageMoveError{
			Reason: domain.StorageMoveNoSpace, Storage: fromPath, Target: toPath, Needed: uint64(plan.Size), Free: free,
		}
	}
	return plan, nil
}

// checkTarget refuses to move the storage from from to to where it already
// is or inside it, as links lead, to a folder holding a storage, or to one
// that cannot be written to. It returns to or the nearest folder above it
// that exists.
func checkTarget(from, to domain.HostPath) (string, error) {
	if err := domain.CheckStorageMove(from, to, realpath.Resolve); err != nil {
		return "", err
	}
	for _, name := range storageDirs {
		if _, err := os.Lstat(filepath.Join(to.String(), name)); err == nil {
			return "", &domain.StorageMoveError{
				Reason: domain.StorageMoveOccupied, Storage: from, Target: to, Occupied: to.Join(name),
			}
		}
	}
	parent := existingParent(to.String())
	if !writable(parent) {
		return "", &domain.StorageMoveError{Reason: domain.StorageMoveReadOnly, Storage: from, Target: to}
	}
	return parent, nil
}

// existingParent is path or the nearest folder above it that exists.
func existingParent(path string) string {
	for {
		if _, err := os.Stat(path); err == nil {
			return path
		}
		up := filepath.Dir(path)
		if up == path {
			return path
		}
		path = up
	}
}

// writable reports whether a folder can be made in dir, trying it.
func writable(dir string) bool {
	probe, err := os.MkdirTemp(dir, ".cago-move-check-")
	if err != nil {
		return false
	}
	_ = os.Remove(probe)
	return true
}

// renames reports whether a folder of from can be renamed into to, as a
// move first tries, trying it with an empty one: a rename fails between
// disks, but also between mount points and through junctions to another
// disk, which comparing drive letters would miss.
func (d storageDisks) renames(from, to string) bool {
	probe, err := os.MkdirTemp(from, ".cago-move-check-")
	if err != nil {
		return false
	}
	moved := filepath.Join(to, filepath.Base(probe))
	if err := d.rename(probe, moved); err != nil {
		_ = os.Remove(probe)
		return false
	}
	_ = os.Remove(moved)
	return true
}

// measure adds up the sizes of the regular files of the storage's
// directories in dir, which a copy writes; links are copied as links. It
// gives up, with false, on what it cannot read, and when ctx ends.
func measure(ctx context.Context, dir string) (int64, bool) {
	var total int64
	for _, name := range storageDirs {
		err := filepath.WalkDir(filepath.Join(dir, name), func(_ string, e fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // gone meanwhile, or never there
			}
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if !e.Type().IsRegular() {
				return nil // folders, links, junctions, sockets
			}
			info, err := e.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			total += info.Size()
			return nil
		})
		if err != nil {
			return 0, false
		}
	}
	return total, ctx.Err() == nil
}
