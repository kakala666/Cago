// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/downloader"
	"gotest.tools/v3/assert"
)

// cacheImage puts a downloaded image into a Lima download cache, as Lima does.
func cacheImage(t *testing.T, cacheDir, url string) string {
	t.Helper()
	entry := filepath.Join(cacheDir, "download", "by-url-sha256", downloader.CacheKey(url))
	assert.NilError(t, os.MkdirAll(entry, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(entry, "url"), []byte(url), 0o644))
	assert.NilError(t, os.WriteFile(filepath.Join(entry, "data"), []byte("qcow2"), 0o644))
	return entry
}

// Machines keep their own copy of the image they were created from, so the
// cache needs only the images new Machines would download.
func TestPruneImageCache_KeepsOnlyTheCurrentImages(t *testing.T) {
	t.Parallel()
	cache := t.TempDir()
	current := cacheImage(t, cache, "https://github.com/kakala666/Cago/releases/download/image-debian13-20261213/golden.qcow2")
	mirror := cacheImage(t, cache, "https://mirror.example/cago/image-debian13-20261213/golden.qcow2")
	old := cacheImage(t, cache, "https://github.com/kakala666/Cago/releases/download/image-debian13-20261206/golden.qcow2")
	debian := cacheImage(t, cache, "https://cloud.debian.org/images/cloud/trixie/debian-13-genericcloud-amd64.qcow2")

	removed, err := pruneImageCache(cache, []string{
		"https://github.com/kakala666/Cago/releases/download/image-debian13-20261213/golden.qcow2",
		"https://mirror.example/cago/image-debian13-20261213/golden.qcow2",
		"https://github.com/kakala666/Cago/releases/download/image-debian13-20261213/minimal.qcow2", // never downloaded
	})

	assert.NilError(t, err)
	assert.Equal(t, removed, 2)
	for _, kept := range []string{current, mirror} {
		_, err := os.Stat(kept)
		assert.NilError(t, err)
	}
	for _, gone := range []string{old, debian} {
		_, err := os.Stat(gone)
		assert.Assert(t, os.IsNotExist(err), "%s is still cached", gone)
	}

	removed, err = pruneImageCache(t.TempDir(), nil)
	assert.NilError(t, err, "an empty cache")
	assert.Equal(t, removed, 0)
}
