// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package realpath

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// volumeNameDOS asks GetFinalPathNameByHandle for a path with a drive
// letter (FILE_NAME_NORMALIZED | VOLUME_NAME_DOS, both 0), which
// golang.org/x/sys does not name.
const volumeNameDOS = 0

// resolve asks Windows for the final path of what path opens, through
// symbolic links, junctions and mount points: what a rename or a copy
// there writes to.
func resolve(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", &os.PathError{Op: "resolve", Path: path, Err: err}
	}
	// No access is asked for, only the handle; backup semantics opens
	// folders too.
	h, err := windows.CreateFile(name, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", &os.PathError{Op: "resolve", Path: path, Err: err}
	}
	defer windows.CloseHandle(h) //nolint:errcheck // opened only to ask its path
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), volumeNameDOS)
		if err != nil {
			// A volume without a drive letter, for one.
			return "", &os.PathError{Op: "resolve", Path: path, Err: err}
		}
		if int(n) < len(buf) {
			return dosPath(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n) // n counts the terminating NUL then
	}
}

// dosPath is p without the \\?\ the final path starts with: C:\..., or
// \\server\share\... for a network share.
func dosPath(p string) string {
	if rest, ok := strings.CutPrefix(p, `\\?\UNC\`); ok {
		return `\\` + rest
	}
	return strings.TrimPrefix(p, `\\?\`)
}
