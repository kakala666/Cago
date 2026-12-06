// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package lima

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

// fakeVirtiofsd writes a shell script standing in for virtiofsd.
func fakeVirtiofsd(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "virtiofsd")
	assert.NilError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755))
	return path
}

func TestVirtiofsdThatListensIsUsable(t *testing.T) {
	t.Parallel()
	// Like virtiofsd: enter the sandbox, then create the socket and wait.
	path := fakeVirtiofsd(t, `while [ $# -gt 0 ]; do [ "$1" = --socket-path ] && sock=$2; shift; done
touch "$sock"; exec sleep 30
`)
	assert.NilError(t, ProbeVirtiofsd(t.Context(), path))
}

func TestVirtiofsdThatCannotEnterItsSandboxIsNot(t *testing.T) {
	t.Parallel()
	path := fakeVirtiofsd(t, `echo "Error entering sandbox: CleanMount(Permission denied)" >&2; exit 1
`)
	err := ProbeVirtiofsd(t.Context(), path)
	assert.ErrorContains(t, err, "Error entering sandbox")
}

func TestAMissingVirtiofsdIsNotUsable(t *testing.T) {
	t.Parallel()
	assert.Assert(t, ProbeVirtiofsd(t.Context(), filepath.Join(t.TempDir(), "virtiofsd")) != nil)
}
