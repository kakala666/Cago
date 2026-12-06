// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/sshagent"
)

// SettingsFile is where cagod leaves a Machine's Egress for cago-supervisor,
// in the instance directory, at every start.
const SettingsFile = "egress.json"

// Settings are a Machine's Egress as cago-supervisor needs it. They never
// hold the proxy password, which stays in the host credential store.
type Settings struct {
	Mode  domain.EgressMode `json:"mode"`
	Proxy string            `json:"proxy,omitempty"` // URL, never with a password
	// HostPorts are the host ports the Machine may reach (Host Access).
	HostPorts []uint16 `json:"hostPorts,omitempty"`
	// SSHAgent is the Machine's ssh-agent: key file paths, never keys.
	SSHAgent sshagent.Config `json:"sshAgent,omitzero"`
}

// SettingsFor returns the Settings of a Machine's Egress and Host Access.
func SettingsFor(e domain.Egress, access domain.HostAccess) Settings {
	s := Settings{Mode: e.Mode()}
	for _, p := range access.Ports() {
		s.HostPorts = append(s.HostPorts, p.Number())
	}
	if p, ok := e.Proxy(); ok {
		u := url.URL{Scheme: string(p.Scheme()), Host: net.JoinHostPort(p.Host(), strconv.Itoa(int(p.Port())))}
		if p.Username() != "" {
			u.User = url.User(p.Username())
		}
		s.Proxy = u.String()
	}
	return s
}

// WriteSettings replaces the Settings in the instance directory dir.
func WriteSettings(dir string, s Settings) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, SettingsFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, SettingsFile))
}

// ReadSettings reads the Settings in the instance directory dir. Without a
// file (a VM created before Egress was enforced) the Machine is Direct.
func ReadSettings(dir string) (Settings, error) {
	data, err := os.ReadFile(filepath.Join(dir, SettingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{Mode: domain.EgressDirect}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", SettingsFile, err)
	}
	if _, err := domain.ParseEgressMode(string(s.Mode)); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", SettingsFile, err)
	}
	return s, nil
}

// ProxyURL returns the proxy of the Proxy mode.
func (s Settings) ProxyURL() (domain.Proxy, bool) {
	if s.Proxy == "" {
		return domain.Proxy{}, false
	}
	p, err := domain.ParseProxy(s.Proxy)
	if err != nil {
		return domain.Proxy{}, false
	}
	return p, true
}

// Dialer returns the Dialer of the Settings' mode. password is asked for only
// when the proxy has a username.
func (s Settings) Dialer(password func() (string, error)) (Dialer, error) {
	switch s.Mode {
	case domain.EgressOffline:
		return Offline, nil
	case domain.EgressProxy:
		p, ok := s.ProxyURL()
		if !ok {
			return nil, fmt.Errorf("invalid proxy %q", s.Proxy)
		}
		var pw string
		if p.Username() != "" {
			var err error
			if pw, err = password(); err != nil {
				return nil, fmt.Errorf("proxy password: %w", err)
			}
		}
		return ProxyDialer(p, pw)
	default:
		return &net.Dialer{}, nil
	}
}
