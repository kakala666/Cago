// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package hostsetup_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/hostsetup"
)

// host is a Linux host's filesystem under a temporary root, with AppArmor
// on or off, and the commands run on it.
type host struct {
	root string
	ran  [][]string
}

func newHost(t *testing.T, apparmor bool) *host {
	t.Helper()
	h := &host{root: t.TempDir()}
	if apparmor {
		assert.NilError(t, os.MkdirAll(filepath.Join(h.root, "sys", "kernel", "security", "apparmor"), 0o755))
	}
	return h
}

func (h *host) options(goos string) hostsetup.Options {
	return hostsetup.Options{
		GOOS: goos, Root: h.root, Virtiofsd: "/opt/cago/bin/virtiofsd",
		Run: func(name string, args ...string) error {
			h.ran = append(h.ran, append([]string{name}, args...))
			return nil
		},
	}
}

// Ubuntu 23.10 and later forbid unprivileged user namespaces, which
// virtiofsd's sandbox needs: the profile allows them for Cago's virtiofsd
// alone.
func TestSetup_AllowsVirtiofsdItsSandbox(t *testing.T) {
	t.Parallel()
	h := newHost(t, true)

	done, err := hostsetup.Setup(h.options("linux"))

	assert.NilError(t, err)
	profile := filepath.Join(h.root, "etc", "apparmor.d", "cago-virtiofsd")
	data, err := os.ReadFile(profile)
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(string(data), "profile cago-virtiofsd /opt/cago/bin/virtiofsd flags=(unconfined) {"), "%s", data)
	assert.Assert(t, strings.Contains(string(data), "userns,"))
	assert.Assert(t, !strings.Contains(string(data), "@VIRTIOFSD@"))
	assert.DeepEqual(t, h.ran, [][]string{{"apparmor_parser", "-r", "/etc/apparmor.d/cago-virtiofsd"}})
	assert.DeepEqual(t, done, []string{"AppArmor profile /etc/apparmor.d/cago-virtiofsd"})
}

func TestSetup_NothingToDo(t *testing.T) {
	t.Parallel()
	for name, h := range map[string]*host{"linux without AppArmor": newHost(t, false), "windows": newHost(t, true)} {
		goos := "linux"
		if name == "windows" {
			goos = "windows"
		}
		done, err := hostsetup.Setup(h.options(goos))
		assert.NilError(t, err, name)
		assert.Equal(t, len(done), 0, name)
		assert.Equal(t, len(h.ran), 0, name)
	}
}
