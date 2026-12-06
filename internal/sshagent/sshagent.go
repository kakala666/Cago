// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package sshagent is a Machine's ssh-agent, served from the host side
// (ADR-0007: private keys never enter the Machine as files). It either holds
// an Identity's keys in memory or forwards to the host user's own agent.
package sshagent

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// Config is an Identity's SSH configuration as the supervisor needs it.
type Config struct {
	// HostAgent forwards the host user's own ssh-agent.
	HostAgent bool `json:"hostAgent,omitempty"`
	// Keys are private key files on the host, held in memory by an agent of
	// the Machine's own.
	Keys []string `json:"keys,omitempty"`
}

// Handler returns how to serve the Machine's ssh-agent connections, or nil
// when cfg gives the Machine no agent.
func Handler(cfg Config) (func(net.Conn), error) {
	return HandlerWith(cfg, dialHostAgent)
}

// HandlerWith is Handler with the way to reach the host's agent.
func HandlerWith(cfg Config, dialHost func() (net.Conn, error)) (func(net.Conn), error) {
	switch {
	case cfg.HostAgent:
		return func(c net.Conn) {
			defer c.Close()
			host, err := dialHost()
			if err != nil {
				return
			}
			defer host.Close()
			var wg sync.WaitGroup
			wg.Go(func() { _, _ = io.Copy(host, c); host.Close() })
			_, _ = io.Copy(c, host)
			c.Close()
			wg.Wait()
		}, nil
	case len(cfg.Keys) > 0:
		keyring := agent.NewKeyring()
		for _, path := range cfg.Keys {
			key, err := loadKey(path)
			if err != nil {
				return nil, err
			}
			// The comment is the file's name: where it lives on the host is
			// none of the Machine's business.
			if err := keyring.Add(agent.AddedKey{PrivateKey: key, Comment: filepath.Base(path)}); err != nil {
				return nil, fmt.Errorf("ssh key %s: %w", path, err)
			}
		}
		return func(c net.Conn) {
			defer c.Close()
			_ = agent.ServeAgent(keyring, c)
		}, nil
	default:
		return nil, nil
	}
}

func loadKey(path string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ssh key: %w", err)
	}
	key, err := ssh.ParseRawPrivateKey(data)
	if _, missing := errors.AsType[*ssh.PassphraseMissingError](err); missing {
		return nil, fmt.Errorf("ssh key %s is protected by a passphrase, which Cago cannot ask for; "+
			"add it to your own ssh-agent and use ssh.hostAgent instead", path)
	}
	if err != nil {
		return nil, fmt.Errorf("ssh key %s: %w", path, err)
	}
	return key, nil
}
