// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// storageService is the settings service of a cagod whose storage is in
// its configuration directory, and that directory.
func storageService(t *testing.T, lang i18n.Lang) (s *ui.SettingsService, storageDir string) {
	t.Helper()
	d := cagodtest.New(t, cagodtest.Options{})
	s = ui.NewSettingsService(connect(t, d, lang), &picker{})
	got, err := s.Get(t.Context())
	assert.NilError(t, err)
	return s, got.StorageDir
}

// writeFile writes a file of size bytes at path: a sparse one, which a copy
// writes out whole.
func writeFile(t *testing.T, path string, size int64) {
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

func otherDisk(string, string) error { return errors.New("not the same device") }

func serviceError(t *testing.T, err error) *ui.ServiceError {
	t.Helper()
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	return uiErr
}

func TestPlanStorageMove_SameDiskRenames(t *testing.T) {
	t.Parallel()
	s, from := storageService(t, i18n.English)
	writeFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 1<<20)
	parent := t.TempDir()
	to := filepath.Join(parent, "CagoData")
	before, beforeTarget := entries(t, from), entries(t, parent)

	got, err := s.PlanStorageMove(t.Context(), to)

	assert.NilError(t, err)
	assert.Equal(t, got.From, from)
	assert.Equal(t, got.To, to)
	assert.Assert(t, got.SameDisk, "two temporary directories are on one disk")
	// Trying it out leaves nothing behind.
	assert.DeepEqual(t, entries(t, from), before)
	assert.DeepEqual(t, entries(t, parent), beforeTarget)
}

func TestPlanStorageMove_AnotherDiskMeasuresWhatIsCopied(t *testing.T) {
	t.Parallel()
	s, from := storageService(t, i18n.English)
	s.SetStorageDisks(otherDisk, func(string) (uint64, error) { return 1 << 40, nil }, 0)
	// The size of a file, not the space it takes: a copy fills sparse files.
	writeFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 3<<20)
	writeFile(t, filepath.Join(from, "images", "ubuntu.qcow2"), 1000)
	// What is not moved: the rest of the configuration directory.
	writeFile(t, filepath.Join(from, "elsewhere.img"), 5<<20)
	big := filepath.Join(t.TempDir(), "big")
	writeFile(t, big, 7<<20)
	// A link is copied as a link, not what it points at.
	if err := os.Symlink(big, filepath.Join(from, "lima", "work", "link")); err != nil {
		t.Logf("no symbolic links here: %v", err)
	}
	to := filepath.Join(t.TempDir(), "CagoData")

	got, err := s.PlanStorageMove(t.Context(), to)

	assert.NilError(t, err)
	assert.Assert(t, !got.SameDisk)
	assert.Assert(t, got.Measured)
	assert.Equal(t, got.Size, int64(3<<20+1000))
	assert.Assert(t, !slices.Contains(entries(t, filepath.Dir(to)), "CagoData"), "not created")
}

func TestPlanStorageMove_NothingToCopy(t *testing.T) {
	t.Parallel()
	s, _ := storageService(t, i18n.English)
	s.SetStorageDisks(otherDisk, nil, 0)

	got, err := s.PlanStorageMove(t.Context(), filepath.Join(t.TempDir(), "CagoData"))

	assert.NilError(t, err)
	assert.Assert(t, got.Measured)
	assert.Equal(t, got.Size, int64(0))
}

func TestPlanStorageMove_MeasuringTooLongGivesNoSize(t *testing.T) {
	t.Parallel()
	s, from := storageService(t, i18n.English)
	// Out of time at once: a timer of a nanosecond may fire only after the
	// measuring, on Windows' coarse clock.
	s.SetStorageDisks(otherDisk, func(string) (uint64, error) { return 0, nil }, -time.Nanosecond)
	writeFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 1<<20)

	got, err := s.PlanStorageMove(t.Context(), filepath.Join(t.TempDir(), "CagoData"))

	assert.NilError(t, err, "no size, no check of the free space")
	assert.Assert(t, !got.Measured)
	assert.Equal(t, got.Size, int64(0))
}

func TestPlanStorageMove_UnreadableGivesNoSize(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory the user cannot read")
	}
	s, from := storageService(t, i18n.English)
	s.SetStorageDisks(otherDisk, nil, 0)
	locked := filepath.Join(from, "lima", "work")
	writeFile(t, filepath.Join(locked, "diffdisk"), 1<<20)
	assert.NilError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	got, err := s.PlanStorageMove(t.Context(), filepath.Join(t.TempDir(), "CagoData"))

	assert.NilError(t, err)
	assert.Assert(t, !got.Measured)
}

func TestPlanStorageMove_Canceled(t *testing.T) {
	t.Parallel()
	s, from := storageService(t, i18n.English)
	s.SetStorageDisks(otherDisk, nil, 0)
	writeFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 1<<20)
	ctx, cancel := context.WithCancel(t.Context())
	// Once the settings are read: the frontend no longer needs the answer.
	s.SetStorageDisks(func(string, string) error {
		cancel()
		return errors.New("not the same device")
	}, nil, 0)

	_, err := s.PlanStorageMove(ctx, filepath.Join(t.TempDir(), "CagoData"))

	assert.Equal(t, serviceError(t, err).Code, ui.CodeCanceled)
}

func TestPlanStorageMove_NotEnoughSpace(t *testing.T) {
	t.Parallel()
	s, from := storageService(t, i18n.Chinese)
	s.SetStorageDisks(otherDisk, func(string) (uint64, error) { return 512 << 20, nil }, 0)
	writeFile(t, filepath.Join(from, "lima", "work", "diffdisk"), 3<<30)
	to := filepath.Join(t.TempDir(), "CagoData")

	_, err := s.PlanStorageMove(t.Context(), to)

	uiErr := serviceError(t, err)
	assert.Equal(t, uiErr.Code, ui.CodeStorageNoSpace)
	assert.Equal(t, uiErr.Message, "要复制约 3.0 GiB，但 "+to+" 所在的盘只剩 512.0 MiB 可用空间。")
}

func TestPlanStorageMove_BadTargets(t *testing.T) {
	t.Parallel()
	s, from := storageService(t, i18n.English)
	occupied := t.TempDir()
	assert.NilError(t, os.Mkdir(filepath.Join(occupied, "images"), 0o700))
	file := filepath.Join(t.TempDir(), "file")
	writeFile(t, file, 1)

	for _, tc := range []struct {
		name, to, code, message string
	}{
		{"where it is", from, ui.CodeStorageSame, "The storage is already in " + from + "."},
		{
			"inside it", filepath.Join(from, "lima", "x"), ui.CodeStorageInside,
			filepath.Join(from, "lima", "x") + " is inside the storage's folder " + from + ": choose a folder outside it.",
		},
		{
			"holding a storage", occupied, ui.CodeStorageOccupied,
			filepath.Join(occupied, "images") + " already exists: choose a folder without lima or images in it.",
		},
		{
			"not writable", filepath.Join(file, "sub"), ui.CodeStorageReadOnly,
			filepath.Join(file, "sub") + " cannot be written to: choose another folder.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.PlanStorageMove(t.Context(), tc.to)
			uiErr := serviceError(t, err)
			assert.Equal(t, uiErr.Code, tc.code)
			assert.Equal(t, uiErr.Message, tc.message)
		})
	}
}

// linkDir makes link lead to the folder target: a junction on Windows (as
// mklink /J makes, which needs no privilege), a symbolic link elsewhere.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
		assert.NilError(t, err, "mklink: %s", out)
		// Removes the junction, not what it leads to.
		t.Cleanup(func() { assert.NilError(t, os.Remove(link)) })
		return
	}
	assert.NilError(t, os.Symlink(target, link))
}

// Through a link or a junction, as cagod checks it.
func TestPlanStorageMove_ThroughLinks(t *testing.T) {
	t.Parallel()
	s, from := storageService(t, i18n.English)
	assert.NilError(t, os.MkdirAll(filepath.Join(from, "inner"), 0o700))
	links := t.TempDir()
	self, inner := filepath.Join(links, "self"), filepath.Join(links, "inner")
	linkDir(t, from, self)
	linkDir(t, filepath.Join(from, "inner"), inner)
	outside := filepath.Join(links, "outside")
	linkDir(t, t.TempDir(), outside)

	for to, code := range map[string]string{
		self:                                ui.CodeStorageSame,
		inner:                               ui.CodeStorageInside,
		filepath.Join(self, "deeper"):       ui.CodeStorageInside,
		filepath.Join(inner, "deeper", "x"): ui.CodeStorageInside,
	} {
		_, err := s.PlanStorageMove(t.Context(), to)
		assert.Equal(t, serviceError(t, err).Code, code, to)
	}
	plan, err := s.PlanStorageMove(t.Context(), outside)
	assert.NilError(t, err)
	assert.Equal(t, plan.To, outside)
	assert.Assert(t, plan.SameDisk, "renamed through the link, on the same disk")
}

func TestPlanStorageMove_ReadOnlyFolder(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the user cannot write to")
	}
	s, _ := storageService(t, i18n.English)
	locked := t.TempDir()
	assert.NilError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	_, err := s.PlanStorageMove(t.Context(), locked)

	assert.Equal(t, serviceError(t, err).Code, ui.CodeStorageReadOnly)
}
