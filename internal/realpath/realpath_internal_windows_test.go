// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package realpath

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestDOSPath(t *testing.T) {
	t.Parallel()
	for final, want := range map[string]string{
		`\\?\C:\Users\me`:             `C:\Users\me`,
		`\\?\C:\`:                     `C:\`,
		`\\?\UNC\server\share\folder`: `\\server\share\folder`,
		`C:\already`:                  `C:\already`,
	} {
		assert.Equal(t, dosPath(final), want, final)
	}
}
