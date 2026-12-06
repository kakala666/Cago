// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lima-vm/lima/v2/pkg/downloader"
	"github.com/sirupsen/logrus"
)

// PruneImages removes the downloaded images that are not in keep from Lima's
// download cache. A Machine keeps its own copy of the image it was created
// from, so the cache needs only the images new Machines would download.
func (r *Runtime) PruneImages(_ context.Context, keep []string) error {
	r.storage.RLock()
	defer r.storage.RUnlock()
	cacheDir := os.Getenv("LIMA_CACHE_HOME")
	if cacheDir == "" {
		return nil // Lima's cache in the user's cache directory is not Cago's
	}
	removed, err := pruneImageCache(cacheDir, keep)
	if removed > 0 {
		logrus.Infof("Removed %d images that new machines no longer use", removed)
	}
	return err
}

// pruneImageCache removes the entries of the download cache in cacheDir whose
// URL is not in keep, and returns how many it removed. A download in progress
// holds its entry's lock, which removing an entry waits for.
func pruneImageCache(cacheDir string, keep []string) (int, error) {
	entries, err := downloader.CacheEntries(downloader.WithCacheDir(cacheDir))
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	for _, dir := range entries {
		url, err := os.ReadFile(filepath.Join(dir, "url"))
		if errors.Is(err, fs.ErrNotExist) {
			continue // a lock file, or an entry still being created
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if slices.Contains(keep, strings.TrimSpace(string(url))) {
			continue
		}
		if err := downloader.RemoveCacheEntry(dir); err != nil {
			errs = append(errs, err)
			continue
		}
		removed++
	}
	return removed, errors.Join(errs...)
}
