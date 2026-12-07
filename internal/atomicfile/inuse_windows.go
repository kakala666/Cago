// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package atomicfile

import (
	"errors"

	"golang.org/x/sys/windows"
)

// inUse reports whether err is how Windows refuses a file another handle
// holds: renaming over it fails with ERROR_ACCESS_DENIED, opening it while
// it is renamed over with ERROR_SHARING_VIOLATION.
func inUse(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
