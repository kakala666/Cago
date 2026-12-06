// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

func TestEnvKeepsLimaInsideTheStorageDir(t *testing.T) {
	t.Parallel()
	dataDir := filepath.Join("E:", "tmp", "Cago")
	assert.DeepEqual(t, Env(dataDir), map[string]string{
		"LIMA_HOME":       filepath.Join(dataDir, "lima"),
		"LIMA_CACHE_HOME": filepath.Join(dataDir, "images"), // ARCHITECTURE.md: images/ is the Image cache
	})
}

// Lima runs qemu-system-* and qemu-img found on PATH, and QEMU finds its DLLs
// and firmware next to itself: the QEMU that comes with Cago goes first.
func TestPathWithQEMU_PutsCagosQEMUFirst(t *testing.T) {
	t.Parallel()
	bin := filepath.Join("C:", "Cago", "bin")
	sep := string(filepath.ListSeparator)
	assert.Equal(t, PathWithQEMU(bin, `C:\Windows`+sep+`C:\Program Files\QEMU`),
		filepath.Join(bin, "qemu")+sep+`C:\Windows`+sep+`C:\Program Files\QEMU`)
	assert.Equal(t, PathWithQEMU(bin, ""), filepath.Join(bin, "qemu"))
}
