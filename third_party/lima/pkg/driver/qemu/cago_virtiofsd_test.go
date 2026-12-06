// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// (Cago) Tests for using the virtiofsd that comes with Cago.

package qemu

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

func TestFindVirtiofsdPrefersCagosOwn(t *testing.T) {
	own := filepath.Join(t.TempDir(), "virtiofsd")
	assert.NilError(t, os.WriteFile(own, []byte("#!/bin/sh\n"), 0o755))
	t.Setenv(CagoVirtiofsdEnv, own)

	got, err := FindVirtiofsd(t.Context(), "/nonexistent/bin/qemu-system-x86_64")
	assert.NilError(t, err)
	assert.Equal(t, got, own)
}

func TestFindVirtiofsdRejectsAMissingOwn(t *testing.T) {
	t.Setenv(CagoVirtiofsdEnv, filepath.Join(t.TempDir(), "missing"))

	_, err := FindVirtiofsd(t.Context(), "/nonexistent/bin/qemu-system-x86_64")
	assert.ErrorContains(t, err, "missing")
}
