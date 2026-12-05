// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package platform_test

import (
	"runtime"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/platform"
)

// TestDetectHost reads the real host settings; it only checks they are usable.
func TestDetectHost(t *testing.T) {
	h, err := platform.DetectHost()
	assert.NilError(t, err)
	assert.Assert(t, h.HomeDir().String() != "")
	free, known := h.AvailableMemory()
	if runtime.GOOS != "darwin" {
		assert.Assert(t, known && free.Bytes() > 0, "available memory is read on Windows and Linux")
	}
	t.Logf("language=%q timezone=%q home=%q free=%s", h.Language(), h.Timezone(), h.HomeDir(), free)
}
