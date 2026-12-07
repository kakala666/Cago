// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// StorageMoveReason is why the storage cannot move to a folder.
type StorageMoveReason string

// Reasons the storage cannot move to a folder; they are reason codes too.
const (
	// StorageMoveSame: the storage is already there.
	StorageMoveSame StorageMoveReason = "storage-same"
	// StorageMoveInside: the folder is inside the storage's, where a copy
	// would go into what it copies.
	StorageMoveInside StorageMoveReason = "storage-inside"
	// StorageMoveOccupied: the folder already holds a storage's lima or
	// images, which a move does not overwrite.
	StorageMoveOccupied StorageMoveReason = "storage-occupied"
	// StorageMoveReadOnly: the folder cannot be written to.
	StorageMoveReadOnly StorageMoveReason = "storage-read-only"
	// StorageMoveNoSpace: the copy would not fit on the folder's disk.
	StorageMoveNoSpace StorageMoveReason = "storage-no-space"
)

// StorageMoveError reports a folder the storage cannot move to.
type StorageMoveError struct {
	Reason StorageMoveReason
	// Storage is where the storage is; Target, the folder asked for, both
	// as given (not as links resolve them).
	Storage, Target HostPath
	// Occupied is what the folder already holds, for StorageMoveOccupied.
	Occupied HostPath
	// Needed is how many bytes a copy writes and Free how many the
	// folder's disk has free, for StorageMoveNoSpace.
	Needed, Free uint64
}

func (e *StorageMoveError) Error() string {
	switch e.Reason {
	case StorageMoveSame:
		return fmt.Sprintf("the storage is already in %s", e.Storage)
	case StorageMoveOccupied:
		return fmt.Sprintf("%s already exists; choose a folder without lima or images in it", e.Occupied)
	case StorageMoveReadOnly:
		return fmt.Sprintf("%s cannot be written to; choose another folder", e.Target)
	case StorageMoveNoSpace:
		return fmt.Sprintf("about %s is copied, but the disk of %s has only %s free", ByteText(e.Needed), e.Target, ByteText(e.Free))
	}
	return fmt.Sprintf("%s is inside the storage's folder %s", e.Target, e.Storage)
}

// ByteText renders n bytes in binary units, as the CLI does: "150.0 MiB".
func ByteText(n uint64) string {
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

// CheckStorageMove refuses to move the storage to target where it already
// is or inside it: as the paths are written (case-insensitively on Windows)
// and, with resolve (realpath.Resolve; nil not to), as the links and
// junctions on the way to each lead, as far as each exists.
func CheckStorageMove(storage, target HostPath, resolve func(string) (string, error)) error {
	check := func(s, t HostPath) error {
		if t.Equal(s) {
			return &StorageMoveError{Reason: StorageMoveSame, Storage: storage, Target: target}
		}
		if _, ok := t.RelativeTo(s); ok {
			return &StorageMoveError{Reason: StorageMoveInside, Storage: storage, Target: target}
		}
		return nil
	}
	if err := check(storage, target); err != nil || resolve == nil {
		return err
	}
	return check(resolveHostPath(storage, resolve), resolveHostPath(target, resolve))
}

// resolveHostPath is p with resolve applied to the longest part of it that
// resolves (that exists), and the rest appended; p if none does.
func resolveHostPath(p HostPath, resolve func(string) (string, error)) HostPath {
	var rest []string
	for at := p; ; {
		if target, err := resolve(at.String()); err == nil {
			r, err := ParseHostPath(target)
			if err != nil {
				return p
			}
			for _, name := range slices.Backward(rest) {
				r = r.Join(name)
			}
			return r
		}
		parent, base, ok := at.split()
		if !ok {
			return p
		}
		rest = append(rest, base)
		at = parent
	}
}

// split returns p's parent and last element; false for a root.
func (p HostPath) split() (parent HostPath, base string, ok bool) {
	if !p.windows {
		if p.value == "/" {
			return p, "", false
		}
		return HostPath{value: path.Dir(p.value)}, path.Base(p.value), true
	}
	i := strings.LastIndex(p.value, `\`)
	if i < 0 || i+1 == len(p.value) {
		return p, "", false // C:\
	}
	dir := p.value[:i]
	if i == 2 {
		dir = p.value[:3] // C:\
	}
	return HostPath{value: dir, windows: true}, p.value[i+1:], true
}
