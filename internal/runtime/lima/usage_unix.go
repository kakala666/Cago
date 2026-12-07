// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package lima

import (
	"fmt"
	"os"
	"syscall"
)

// fileID identifies a file, whatever the path to it: hard links share one.
type fileID struct{ dev, ino uint64 }

// allocated is the space the file system has allocated to the file at path.
func allocated(path string) (int64, fileID, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return 0, fileID{}, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fileID{}, fmt.Errorf("%s: no file system information", path)
	}
	return st.Blocks * 512, fileID{dev: uint64(st.Dev), ino: st.Ino}, nil //nolint:unconvert,gosec // Dev's type differs between systems
}
