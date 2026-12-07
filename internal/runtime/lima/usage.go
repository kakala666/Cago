// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lima-vm/lima/v2/pkg/limatype/dirnames"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

// Usage reports when the running VM started, as ha.pid's modification time
// (the host agent writes it once it is up, and it survives a restart of
// cagod), and the space the Machine's directory takes on the host's disk.
// A Machine without a VM uses nothing. It does not wait for a start or a
// stop of the Machine, only for a storage move.
func (r *Runtime) Usage(_ context.Context, name domain.MachineName) (app.MachineUsage, error) {
	r.storage.RLock()
	defer r.storage.RUnlock()
	dir, err := dirnames.InstanceDir(name.String())
	if err != nil {
		return app.MachineUsage{}, err
	}
	var u app.MachineUsage
	if fi, err := os.Stat(filepath.Join(dir, filenames.HostAgentPID)); err == nil {
		u.Started = fi.ModTime()
	}
	u.Disk, err = dirUsage(dir)
	return u, err
}

// dirUsage is the space the files in dir take on the disk: what the file
// system has allocated to them, not their apparent size (a disk image is
// sparse). The disk's qcow2 file holds the Snapshots too. It follows
// symbolic links to files, such as a migrated instance's disk (a link to
// diffdisk) or its backing file elsewhere, counting each file once. Files
// that go away meanwhile, and a dir that does not exist, count as nothing.
func dirUsage(dir string) (int64, error) {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	} else if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	seen := map[fileID]bool{}
	var total int64
	count := func(path string) error {
		size, id, err := allocated(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !seen[id] {
			seen[id] = true
			total += size
		}
		return nil
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case d.Type().IsRegular():
			return count(path)
		case d.Type()&fs.ModeSymlink != 0:
			target, err := filepath.EvalSymlinks(path)
			if err != nil {
				return nil //nolint:nilerr // a dangling link takes no space
			}
			if fi, err := os.Stat(target); err == nil && fi.Mode().IsRegular() {
				return count(target)
			}
		}
		return nil // directories, sockets
	})
	return total, err
}
