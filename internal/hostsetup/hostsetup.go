// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package hostsetup does the one-time setup of the host that needs an
// administrator (`sudo cago setup`): on Linux with AppArmor, the profile that
// lets Cago's virtiofsd run its sandbox.
package hostsetup

import (
	_ "embed"
	"os"
	"path"
	"path/filepath"
	"strings"
)

//go:embed cago-virtiofsd.apparmor
var virtiofsdProfile string

// profilePath is where the AppArmor profile goes, from the host's root.
const profilePath = "/etc/apparmor.d/cago-virtiofsd"

// Options describe the host to set up.
type Options struct {
	GOOS string
	// Root is the host's root directory: "/" but in tests.
	Root string
	// Virtiofsd is the absolute path of Cago's virtiofsd.
	Virtiofsd string
	// Run runs a command as the administrator.
	Run func(name string, args ...string) error
}

// Setup sets the host up and lists what it set up; nothing if this host needs
// nothing.
func Setup(o Options) ([]string, error) {
	if o.GOOS != "linux" {
		return nil, nil
	}
	if _, err := os.Stat(filepath.Join(o.Root, "sys", "kernel", "security", "apparmor")); err != nil {
		return nil, nil // no AppArmor: nothing forbids the sandbox
	}
	target := filepath.Join(o.Root, filepath.FromSlash(profilePath))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	profile := strings.ReplaceAll(virtiofsdProfile, "@VIRTIOFSD@", path.Clean(o.Virtiofsd))
	if err := os.WriteFile(target, []byte(profile), 0o644); err != nil { //nolint:gosec // a public profile
		return nil, err
	}
	if err := o.Run("apparmor_parser", "-r", profilePath); err != nil {
		return nil, err
	}
	return []string{"AppArmor profile " + profilePath}, nil
}
