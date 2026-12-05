// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package iso9660util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

// (Cago) Write builds the ISO in a temporary workspace, as large as the ISO
// (cidata.iso: about 30 MB), on every start of an instance. It must not
// leave it behind in the temporary directory.
func TestWriteRemovesItsWorkspace(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp) // Unix
	t.Setenv("TMP", tmp)    // Windows
	t.Setenv("TEMP", tmp)

	iso := filepath.Join(t.TempDir(), "cidata.iso")
	assert.NilError(t, Write(iso, "cidata", []Entry{{Path: "meta-data", Reader: strings.NewReader("instance-id: x\n")}}))

	ok, err := IsISO9660(iso)
	assert.NilError(t, err)
	assert.Assert(t, ok)
	left, err := os.ReadDir(tmp)
	assert.NilError(t, err)
	assert.Equal(t, len(left), 0, "left in the temporary directory: %v", left)
}
