// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/kakala666/cago/internal/domain"
)

// StorageMove is what moving the storage to a folder would do, for the user
// to confirm first.
type StorageMove struct {
	// From is where the storage is now; To, the folder it would go to.
	From string `json:"from"`
	To   string `json:"to"`
	// SameDisk: the storage would be renamed, which is done at once;
	// otherwise it is copied, which takes as long as Size needs.
	SameDisk bool `json:"sameDisk"`
	// Size is how many bytes a copy writes, if Measured: the sizes of the
	// files, not the space they take (a copy fills sparse files).
	Size int64 `json:"size"`
	// Measured: Size is known. Measuring gives up on what it cannot read,
	// and after a while.
	Measured bool `json:"measured"`
}

// Reasons PlanStorageMove refuses a folder.
const (
	// CodeStorageSame: the storage is already there.
	CodeStorageSame = "storage-same"
	// CodeStorageInside: the folder is inside the storage's.
	CodeStorageInside = "storage-inside"
	// CodeStorageOccupied: the folder already holds a storage's lima or
	// images, which a move does not overwrite.
	CodeStorageOccupied = "storage-occupied"
	// CodeStorageReadOnly: the folder cannot be written to.
	CodeStorageReadOnly = "storage-read-only"
	// CodeStorageNoSpace: the copy would not fit on the folder's disk.
	CodeStorageNoSpace = "storage-no-space"
)

// storageEntries are what cagod moves out of the storage directory: the
// Machines' disks and the image cache (internal/runtime/lima's storageDirs).
var storageEntries = []string{"lima", "images"}

// measureTimeout is how long PlanStorageMove measures before it gives up
// on the size.
const measureTimeout = 10 * time.Second

// storageDisks is how PlanStorageMove looks at the disks: tests replace
// them to play another disk.
type storageDisks struct {
	rename  func(from, to string) error
	free    func(dir string) (uint64, error)
	measure time.Duration
}

func systemDisks() storageDisks {
	return storageDisks{rename: os.Rename, free: freeSpace, measure: measureTimeout}
}

// storageProblem is a folder PlanStorageMove refuses, with the arguments of
// its message, error.<code>.
type storageProblem struct {
	code string
	args []any
}

func (e *storageProblem) Error() string { return e.code }

// PlanStorageMove says what moving the storage to dir would do, without
// doing it: whether it is renamed (the same disk) or copied, and then how
// much is copied. It refuses dir where the storage already is, inside it,
// holding a storage, not writable, or without the space for the copy.
// Measuring the copy gives up on what it cannot read and after a while,
// leaving the size unknown.
func (s *SettingsService) PlanStorageMove(ctx context.Context, dir string) (StorageMove, error) {
	current, err := s.Get(ctx)
	if err != nil {
		return StorageMove{}, err
	}
	plan, err := s.disks.plan(ctx, current.StorageDir, dir)
	if p, ok := errors.AsType[*storageProblem](err); ok {
		return StorageMove{}, &ServiceError{Code: p.code, Message: s.b.printer().T("error."+p.code, p.args...)}
	}
	if err != nil {
		return StorageMove{}, s.b.uiError(err)
	}
	return plan, nil
}

func (d storageDisks) plan(ctx context.Context, fromDir, toDir string) (StorageMove, error) {
	from, err := domain.ParseHostPath(fromDir)
	if err != nil {
		return StorageMove{}, err
	}
	to, err := domain.ParseHostPath(toDir)
	if err != nil {
		return StorageMove{}, err
	}
	plan := StorageMove{From: from.String(), To: to.String()}
	if to.Equal(from) {
		return plan, &storageProblem{CodeStorageSame, []any{plan.From}}
	}
	if inside(plan.To, plan.From) {
		return plan, &storageProblem{CodeStorageInside, []any{plan.To, plan.From}}
	}
	for _, name := range storageEntries {
		if _, err := os.Lstat(filepath.Join(plan.To, name)); err == nil {
			return plan, &storageProblem{CodeStorageOccupied, []any{filepath.Join(plan.To, name)}}
		}
	}
	// cagod creates the folder: what holds it now is what is written to.
	parent := existingParent(plan.To)
	if !writable(parent) {
		return plan, &storageProblem{CodeStorageReadOnly, []any{plan.To}}
	}
	plan.SameDisk = d.renames(plan.From, parent)
	if plan.SameDisk {
		return plan, nil
	}
	mctx, cancel := context.WithTimeout(ctx, d.measure)
	defer cancel()
	plan.Size, plan.Measured = measure(mctx, plan.From)
	if err := ctx.Err(); err != nil {
		return StorageMove{}, err
	}
	if !plan.Measured {
		plan.Size = 0
		return plan, nil
	}
	// A size is never negative.
	if free, err := d.free(parent); err == nil && uint64(plan.Size) > free {
		return plan, &storageProblem{CodeStorageNoSpace, []any{sizeText(uint64(plan.Size)), plan.To, sizeText(free)}}
	}
	return plan, nil
}

// inside reports whether path is in dir, or in what dir links to.
func inside(path, dir string) bool {
	return within(path, dir) || within(resolved(path), resolved(dir))
}

// resolved is path with the links on the way to it followed, as far as it
// exists.
func resolved(path string) string {
	parent := existingParent(path)
	target, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return path
	}
	rest, err := filepath.Rel(parent, path)
	if err != nil {
		return path
	}
	return filepath.Join(target, rest)
}

func within(path, dir string) bool {
	p, err := domain.ParseHostPath(path)
	if err != nil {
		return false
	}
	d, err := domain.ParseHostPath(dir)
	if err != nil {
		return false
	}
	_, ok := p.RelativeTo(d)
	return ok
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

// renames reports whether a folder of from can be renamed into to, as
// cagod first tries, trying it with an empty one: a rename fails between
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

// measure adds up the sizes of the regular files of the storage's entries
// in dir, which a copy writes; links are copied as links. It gives up, with
// false, on what it cannot read, and when ctx ends.
func measure(ctx context.Context, dir string) (int64, bool) {
	var total int64
	for _, name := range storageEntries {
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

// sizeText renders n bytes in binary units, as the CLI does: "150.0 MiB".
func sizeText(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n) / 1024
	for _, unit := range []string{"KiB", "MiB", "GiB"} {
		if v < 1024 {
			return fmt.Sprintf("%.1f %s", v, unit)
		}
		v /= 1024
	}
	return fmt.Sprintf("%.1f TiB", v)
}
