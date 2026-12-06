// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package sshagent_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/sshagent"
)

// keyFile writes a new ed25519 private key, encrypted with passphrase if
// it is not empty, and returns its path and public key.
func keyFile(t *testing.T, passphrase string) (string, ssh.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	assert.NilError(t, err)
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(priv, "test key")
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "test key", []byte(passphrase))
	}
	assert.NilError(t, err)
	path := filepath.Join(t.TempDir(), "id_ed25519")
	assert.NilError(t, os.WriteFile(path, pem.EncodeToMemory(block), 0o600))
	sshPub, err := ssh.NewPublicKey(pub)
	assert.NilError(t, err)
	return path, sshPub
}

// listThrough asks the agent behind serve for its keys, as the Machine would.
func listThrough(t *testing.T, serve func(net.Conn)) []*agent.Key {
	t.Helper()
	machine, network := net.Pipe()
	go serve(network)
	defer machine.Close()
	keys, err := agent.NewClient(machine).List()
	assert.NilError(t, err)
	return keys
}

func TestKeysAreServedFromMemory(t *testing.T) {
	t.Parallel()
	path, pub := keyFile(t, "")

	serve, err := sshagent.Handler(sshagent.Config{Keys: []string{path}})
	assert.NilError(t, err)
	keys := listThrough(t, serve)
	assert.Equal(t, len(keys), 1)
	assert.Equal(t, ssh.FingerprintSHA256(keys[0]), ssh.FingerprintSHA256(pub))
	assert.Equal(t, keys[0].Comment, "id_ed25519", "the file's name, not where it lives on the host")
}

func TestPassphraseProtectedKeysAreRefused(t *testing.T) {
	t.Parallel()
	path, _ := keyFile(t, "s3cret")
	_, err := sshagent.Handler(sshagent.Config{Keys: []string{path}})
	assert.ErrorContains(t, err, "passphrase")
	assert.ErrorContains(t, err, path)
}

func TestHostAgentIsForwarded(t *testing.T) {
	t.Parallel()
	host := agent.NewKeyring()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	assert.NilError(t, err)
	assert.NilError(t, host.Add(agent.AddedKey{PrivateKey: priv}))
	hostPub, err := ssh.NewPublicKey(priv.Public())
	assert.NilError(t, err)

	dials := 0
	serve, err := sshagent.HandlerWith(sshagent.Config{HostAgent: true}, func() (net.Conn, error) {
		dials++
		ours, theirs := net.Pipe()
		go func() { _ = agent.ServeAgent(host, theirs) }()
		return ours, nil
	})
	assert.NilError(t, err)
	keys := listThrough(t, serve)
	assert.Equal(t, len(keys), 1)
	assert.Equal(t, ssh.FingerprintSHA256(keys[0]), ssh.FingerprintSHA256(hostPub))
	assert.Equal(t, dials, 1, "one connection to the host's agent per Machine connection")
}

func TestNoAgentWithoutConfiguration(t *testing.T) {
	t.Parallel()
	serve, err := sshagent.Handler(sshagent.Config{})
	assert.NilError(t, err)
	assert.Assert(t, serve == nil)
}
