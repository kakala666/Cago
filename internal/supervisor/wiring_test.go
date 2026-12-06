// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package supervisor_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"golang.org/x/crypto/ssh"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/supervisor"
)

// fakeDriver is a VM driver that only remembers what the supervisor gave it.
type fakeDriver struct {
	mu        sync.Mutex
	socket    string
	dialer    func(context.Context) (net.Conn, error)
	virtiofsd string
}

func (d *fakeDriver) UseNetworkSocket(path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.socket = path
	return nil
}

func (d *fakeDriver) SetGuestAgentDialer(dial func(context.Context) (net.Conn, error)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dialer = dial
}

func (d *fakeDriver) UseVirtiofsd(path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.virtiofsd = path
	return nil
}

func (d *fakeDriver) state() (socket string, hasDialer bool, virtiofsd string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.socket, d.dialer != nil, d.virtiofsd
}

// newSetup returns a Setup for a Machine in a fresh instance directory, with
// a fake driver and no bundled virtiofsd.
func newSetup(t *testing.T) (supervisor.Setup, *fakeDriver) {
	t.Helper()
	dir := shortTempDir(t)
	user := "cago"
	d := &fakeDriver{}
	return supervisor.Setup{
		Instance: &limatype.Instance{
			Name:   "m",
			Dir:    dir,
			Config: &limatype.LimaYAML{User: limatype.User{Name: &user}},
		},
		Driver:       d,
		SSHKeyFile:   writeSSHKey(t),
		VirtiofsdDir: t.TempDir(),
	}, d
}

// shortTempDir is a temporary directory whose path, unlike t.TempDir's, does
// not hold the test's name: the network socket goes in it, and a Unix socket
// path must fit in about 104 bytes (macOS's temporary directory alone is ~50).
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "cago") //nolint:usetesting // t.TempDir's path is too long for a Unix socket
	assert.NilError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func writeSSHKey(t *testing.T) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	assert.NilError(t, err)
	block, err := ssh.MarshalPrivateKey(priv, "test key")
	assert.NilError(t, err)
	file := filepath.Join(t.TempDir(), "id")
	assert.NilError(t, os.WriteFile(file, pem.EncodeToMemory(block), 0o600))
	return file
}

func TestStartServesTheNetworkSocketToTheDriver(t *testing.T) {
	t.Parallel()
	setup, driver := newSetup(t)

	w, err := supervisor.Start(t.Context(), setup)
	assert.NilError(t, err)
	defer w.Stop()

	socket, _, _ := driver.state()
	assert.Equal(t, socket, filepath.Join(setup.Instance.Dir, "net.sock"))
	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "unix", socket)
	assert.NilError(t, err)
	conn.Close()
}

func TestStartGivesTheDriverTheBundledVirtiofsd(t *testing.T) {
	t.Parallel()
	setup, driver := newSetup(t)
	own := filepath.Join(setup.VirtiofsdDir, "virtiofsd")
	assert.NilError(t, os.WriteFile(own, nil, 0o755))

	w, err := supervisor.Start(t.Context(), setup)
	assert.NilError(t, err)
	defer w.Stop()

	_, _, virtiofsd := driver.state()
	assert.Equal(t, virtiofsd, own)
}

func TestStartLeavesVirtiofsdToTheDriverWithoutABundledOne(t *testing.T) {
	t.Parallel()
	setup, driver := newSetup(t)

	w, err := supervisor.Start(t.Context(), setup)
	assert.NilError(t, err)
	defer w.Stop()

	_, _, virtiofsd := driver.state()
	assert.Equal(t, virtiofsd, "")
}

func TestStopUnhooksTheGuestAgentDialer(t *testing.T) {
	t.Parallel()
	setup, driver := newSetup(t)

	w, err := supervisor.Start(t.Context(), setup)
	assert.NilError(t, err)
	_, hooked, _ := driver.state()
	assert.Assert(t, hooked, "the driver should reach the guest agent through the network stack")

	w.Stop()
	_, hooked, _ = driver.state()
	assert.Assert(t, !hooked, "the dialer must not outlive the Machine")
}
