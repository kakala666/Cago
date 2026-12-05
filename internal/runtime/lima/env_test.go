// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

func TestEnvKeepsLimaInsideTheDataDir(t *testing.T) {
	t.Parallel()
	dataDir := filepath.Join("E:", "tmp", "Cago")
	assert.DeepEqual(t, Env(dataDir), map[string]string{
		"LIMA_HOME":       filepath.Join(dataDir, "lima"),
		"LIMA_CACHE_HOME": filepath.Join(dataDir, "images"), // ARCHITECTURE.md: images/ is the Image cache
	})
}
