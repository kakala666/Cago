// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package atomicfile

import (
	"errors"

	"golang.org/x/sys/windows"
)

// renameOverLeavesAGap: renaming over a file is not atomic on Windows. Under
// load, an open of the file in the middle of it was seen to fail with
// ERROR_FILE_NOT_FOUND while only the temporary file was in the directory.
const renameOverLeavesAGap = true

// inUse reports whether err is how Windows refuses a file another handle
// holds: renaming over it fails with ERROR_ACCESS_DENIED, opening it while
// it is renamed over with ERROR_SHARING_VIOLATION.
func inUse(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
