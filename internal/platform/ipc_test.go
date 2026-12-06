// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform_test

import (
	"bufio"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/platform"
)

func TestPipeSecurityDescriptor_OnlyTheOwner(t *testing.T) {
	t.Parallel()
	assert.Equal(t, platform.PipeSecurityDescriptor("S-1-5-21-1-2-3-1001"), "D:P(A;;GA;;;S-1-5-21-1-2-3-1001)",
		"a protected DACL with a single entry: no inherited or Everyone access")
}

// testEndpoint returns a unique endpoint for this test on the running OS.
func testEndpoint(t *testing.T) platform.Endpoint {
	t.Helper()
	if runtime.GOOS == "windows" {
		return platform.Endpoint{Network: "pipe", Address: `\\.\pipe\cago-test-` + rand.Text()[:12]}
	}
	// Not t.TempDir: its path holds the test's name, and a Unix socket path
	// must fit in about 104 bytes (macOS's temporary directory alone is ~50).
	dir, err := os.MkdirTemp("", "cago") //nolint:usetesting // t.TempDir's path is too long for a Unix socket
	assert.NilError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return platform.Endpoint{Network: "unix", Address: filepath.Join(dir, "run", "cagod.sock")}
}

func TestListenAndDial_RoundTrip(t *testing.T) {
	t.Parallel()
	ep := testEndpoint(t)
	l, err := platform.Listen(ep)
	assert.NilError(t, err)
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		line, _ := bufio.NewReader(c).ReadString('\n')
		_, _ = c.Write([]byte("echo " + line))
	}()

	c, err := platform.Dial(t.Context(), ep)
	assert.NilError(t, err)
	defer c.Close()
	_, err = c.Write([]byte("hello\n"))
	assert.NilError(t, err)
	reply, err := bufio.NewReader(c).ReadString('\n')
	assert.NilError(t, err)
	assert.Equal(t, reply, "echo hello\n")
}

func TestListen_RefusesASecondListener(t *testing.T) {
	t.Parallel()
	ep := testEndpoint(t)
	l, err := platform.Listen(ep)
	assert.NilError(t, err)
	defer l.Close()

	_, err = platform.Listen(ep)
	assert.Assert(t, err != nil, "a second cagod must not take over the endpoint")
}
