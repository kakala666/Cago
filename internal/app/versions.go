// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import "fmt"

// ConfigKind is a kind of configuration file that has a version.
type ConfigKind string

// The configuration files that have a version.
const (
	MachineConfig  ConfigKind = "machine"
	IdentityConfig ConfigKind = "identity"
	SettingsConfig ConfigKind = "settings"
)

// ConfigChangedError refuses to save a configuration that changed since the
// caller read it: saving would overwrite the change. The caller reads it
// again and makes its change there.
type ConfigChangedError struct {
	Kind ConfigKind
	Name string // the Machine's or the Identity's; "" for the settings
}

func (e *ConfigChangedError) Error() string {
	if e.Kind == SettingsConfig {
		return "the settings changed since they were read; read them again"
	}
	return fmt.Sprintf("the configuration of %s %s changed since it was read; read it again", e.Kind, e.Name)
}

// checkVersion refuses with ConfigChangedError when the caller read the
// configuration at another version than current; an empty version (a
// caller that does not check) is never refused. Call it while holding the
// configuration's lock, then write before letting go of it.
func checkVersion(kind ConfigKind, name, read, current string) error {
	if read == "" || read == current {
		return nil
	}
	return &ConfigChangedError{Kind: kind, Name: name}
}

// lockMachine and lockIdentity serialize the changes of a Machine's and an
// Identity's configuration. Each returns its unlock.
func (s *Service) lockMachine(name string) func() { return s.configs.lock("machine/" + name) }

func (s *Service) lockIdentity(name string) func() { return s.configs.lock("identity/" + name) }
