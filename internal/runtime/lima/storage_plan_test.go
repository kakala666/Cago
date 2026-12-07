// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// sizedFile writes a file of size bytes at path: a sparse one, which a copy
// writes out whole.
func sizedFile(t *testing.T, path string, size int64) {
	t.Helper()
	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	f, err := os.Create(path)
	assert.NilError(t, err)
	assert.NilError(t, f.Truncate(size))
	assert.NilError(t, f.Close())
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	assert.NilError(t, err)
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

// otherDisk plays a target on another disk than the storage: a rename
// between them fails, and free is what that disk has free.
func otherDisk(free uint64) storageDisks {
	return storageDisks{
		rename:  func(string, string) error { return errors.New("not the same device") },
		free:    func(string) (uint64, error) { return free, nil },
		measure: measureTimeout,
	}
}

func moveErrorOf(t *testing.T, err error) *domain.StorageMoveError {
	t.Helper()
	moveErr, ok := errors.AsType[*domain.StorageMoveError](err)
	assert.Assert(t, ok, "got %v", err)
	return moveErr
}

func TestPlanStorageMove_SameDiskRenames(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	sizedFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 1<<20)
	parent := t.TempDir()
	to := filepath.Join(parent, "CagoData")
	before, beforeTarget := entries(t, from), entries(t, parent)

	got, err := systemDisks().plan(t.Context(), from, to)

	assert.NilError(t, err)
	assert.Assert(t, got.SameDisk, "two temporary directories are on one disk")
	// Trying it out leaves nothing behind.
	assert.DeepEqual(t, entries(t, from), before)
	assert.DeepEqual(t, entries(t, parent), beforeTarget)
}

func TestPlanStorageMove_AnotherDiskMeasuresWhatIsCopied(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	// The size of a file, not the space it takes: a copy fills sparse files.
	sizedFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 3<<20)
	sizedFile(t, filepath.Join(from, "images", "ubuntu.qcow2"), 1000)
	// What is not moved: the rest of the configuration directory.
	sizedFile(t, filepath.Join(from, "elsewhere.img"), 5<<20)
	big := filepath.Join(t.TempDir(), "big")
	sizedFile(t, big, 7<<20)
	// A link is copied as a link, not what it points at.
	if err := os.Symlink(big, filepath.Join(from, "lima", "work", "link")); err != nil {
		t.Logf("no symbolic links here: %v", err)
	}
	to := filepath.Join(t.TempDir(), "CagoData")

	got, err := otherDisk(1<<40).plan(t.Context(), from, to)

	assert.NilError(t, err)
	assert.Assert(t, !got.SameDisk)
	assert.Assert(t, got.Measured)
	assert.Equal(t, got.Size, int64(3<<20+1000))
	assert.Assert(t, !slices.Contains(entries(t, filepath.Dir(to)), "CagoData"), "not created")
}

func TestPlanStorageMove_NothingToCopy(t *testing.T) {
	t.Parallel()
	got, err := otherDisk(0).plan(t.Context(), t.TempDir(), filepath.Join(t.TempDir(), "CagoData"))

	assert.NilError(t, err)
	assert.Assert(t, got.Measured)
	assert.Equal(t, got.Size, int64(0))
}

func TestPlanStorageMove_MeasuringTooLongGivesNoSize(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	sizedFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 1<<20)
	disks := otherDisk(0)
	// Out of time at once: a timer of a nanosecond may fire only after the
	// measuring, on Windows' coarse clock.
	disks.measure = -time.Nanosecond

	got, err := disks.plan(t.Context(), from, filepath.Join(t.TempDir(), "CagoData"))

	assert.NilError(t, err, "no size, no check of the free space")
	assert.Assert(t, !got.Measured)
	assert.Equal(t, got.Size, int64(0))
}

func TestPlanStorageMove_UnreadableGivesNoSize(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory the user cannot read")
	}
	from := t.TempDir()
	locked := filepath.Join(from, "lima", "work")
	sizedFile(t, filepath.Join(locked, "diffdisk"), 1<<20)
	assert.NilError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	got, err := otherDisk(1<<40).plan(t.Context(), from, filepath.Join(t.TempDir(), "CagoData"))

	assert.NilError(t, err)
	assert.Assert(t, !got.Measured)
}

func TestPlanStorageMove_Canceled(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	sizedFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 1<<20)
	ctx, cancel := context.WithCancel(t.Context())
	disks := otherDisk(1 << 40)
	// Before measuring: the client no longer needs the answer.
	disks.rename = func(string, string) error {
		cancel()
		return errors.New("not the same device")
	}

	_, err := disks.plan(ctx, from, filepath.Join(t.TempDir(), "CagoData"))

	assert.ErrorIs(t, err, context.Canceled)
}

func TestPlanStorageMove_NotEnoughSpace(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	sizedFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 3<<30)
	to := filepath.Join(t.TempDir(), "CagoData")

	_, err := otherDisk(512<<20).plan(t.Context(), from, to)

	moveErr := moveErrorOf(t, err)
	assert.Equal(t, moveErr.Reason, domain.StorageMoveNoSpace)
	assert.Equal(t, moveErr.Target.String(), to)
	assert.Equal(t, moveErr.Needed, uint64(3<<30))
	assert.Equal(t, moveErr.Free, uint64(512<<20))
}

func TestPlanStorageMove_BadTargets(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	occupied := t.TempDir()
	assert.NilError(t, os.Mkdir(filepath.Join(occupied, "images"), 0o700))
	file := filepath.Join(t.TempDir(), "file")
	sizedFile(t, file, 1)

	for _, tc := range []struct {
		name, to string
		reason   domain.StorageMoveReason
	}{
		{"where it is", from, domain.StorageMoveSame},
		{"inside it", filepath.Join(from, "lima", "x"), domain.StorageMoveInside},
		{"holding a storage", occupied, domain.StorageMoveOccupied},
		{"not writable", filepath.Join(file, "sub"), domain.StorageMoveReadOnly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := systemDisks().plan(t.Context(), from, tc.to)
			moveErr := moveErrorOf(t, err)
			assert.Equal(t, moveErr.Reason, tc.reason)
			assert.Equal(t, moveErr.Target.String(), tc.to)
		})
	}
}

// Through a link or a junction, as a move checks it.
func TestPlanStorageMove_ThroughLinks(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	assert.NilError(t, os.MkdirAll(filepath.Join(from, "inner"), 0o700))
	links := t.TempDir()
	self, inner := filepath.Join(links, "self"), filepath.Join(links, "inner")
	linkDir(t, from, self)
	linkDir(t, filepath.Join(from, "inner"), inner)
	outside := filepath.Join(links, "outside")
	linkDir(t, t.TempDir(), outside)

	for to, reason := range map[string]domain.StorageMoveReason{
		self:                                domain.StorageMoveSame,
		inner:                               domain.StorageMoveInside,
		filepath.Join(self, "deeper"):       domain.StorageMoveInside,
		filepath.Join(inner, "deeper", "x"): domain.StorageMoveInside,
	} {
		_, err := systemDisks().plan(t.Context(), from, to)
		assert.Equal(t, moveErrorOf(t, err).Reason, reason, to)
	}
	plan, err := systemDisks().plan(t.Context(), from, outside)
	assert.NilError(t, err)
	assert.Assert(t, plan.SameDisk, "renamed through the link, on the same disk")
}

func TestPlanStorageMove_ReadOnlyFolder(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the user cannot write to")
	}
	locked := t.TempDir()
	assert.NilError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	_, err := systemDisks().plan(t.Context(), t.TempDir(), locked)

	assert.Equal(t, moveErrorOf(t, err).Reason, domain.StorageMoveReadOnly)
}

// A move checks the folder as a plan does: it does not copy what the
// folder's disk has no room for.
func TestMoveStorage_ChecksAsAPlanDoes(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	sizedFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 3<<20)
	to := filepath.Join(t.TempDir(), "CagoData")

	err := otherDisk(1<<20).move(t.Context(), from, to)

	assert.Equal(t, moveErrorOf(t, err).Reason, domain.StorageMoveNoSpace)
	_, statErr := os.Stat(to)
	assert.Assert(t, os.IsNotExist(statErr), "nothing made")
	assert.Equal(t, entries(t, filepath.Join(from, "lima", "work"))[0], "diffdisk", "nothing moved")
}
