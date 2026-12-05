// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress_test

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/egress"
)

func TestSettingsReachTheSupervisorWithoutThePassword(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := proxyAt(t, "socks5://alice:hunter2@proxy.example:1080")

	assert.NilError(t, egress.WriteSettings(dir, egress.SettingsFor(domain.ProxyEgress(p))))
	data, err := os.ReadFile(filepath.Join(dir, egress.SettingsFile))
	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(string(data), "hunter2"), "the password must never be written: %s", data)

	s, err := egress.ReadSettings(dir)
	assert.NilError(t, err)
	assert.Equal(t, s.Mode, domain.EgressProxy)
	got, ok := s.ProxyURL()
	assert.Assert(t, ok)
	assert.Equal(t, got.Username(), "alice")
	assert.Equal(t, got.Host(), "proxy.example")
	assert.Equal(t, got.Password(), "")
}

func TestSettingsWithoutAFileAreDirect(t *testing.T) {
	t.Parallel()
	s, err := egress.ReadSettings(t.TempDir())
	assert.NilError(t, err)
	assert.Equal(t, s.Mode, domain.EgressDirect)
}

func TestSettingsMakeTheModesDialer(t *testing.T) {
	t.Parallel()
	noPassword := func() (string, error) { return "", nil }

	d, err := egress.SettingsFor(domain.DirectEgress()).Dialer(noPassword)
	assert.NilError(t, err)
	_, direct := d.(*net.Dialer)
	assert.Assert(t, direct)

	d, err = egress.SettingsFor(domain.OfflineEgress()).Dialer(noPassword)
	assert.NilError(t, err)
	assert.Equal(t, d, egress.Offline)

	asked := false
	_, err = egress.SettingsFor(domain.ProxyEgress(proxyAt(t, "http://alice@proxy.example:3128"))).Dialer(func() (string, error) {
		asked = true
		return "s3cret", nil
	})
	assert.NilError(t, err)
	assert.Assert(t, asked, "a proxy with a username needs its password")

	_, err = egress.SettingsFor(domain.ProxyEgress(proxyAt(t, "http://alice@proxy.example:3128"))).Dialer(func() (string, error) {
		return "", errors.New("not in the credential store")
	})
	assert.ErrorContains(t, err, "not in the credential store")
}
