// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

// StorageChangeError reports settings whose storage is not the current one:
// only MoveStorage moves the storage, along with what it holds.
type StorageChangeError struct {
	// Storage is the current storage directory.
	Storage domain.HostPath
	// Asked is the one the settings name.
	Asked domain.HostPath
}

func (e *StorageChangeError) Error() string {
	return fmt.Sprintf("the storage is %s; moving it to %s takes `cago storage move`, not the settings",
		e.Storage.Slash(), e.Asked.Slash())
}

// Settings returns Cago's own settings, the storage directory they put the
// images and the Machines' disks in, and the settings' version.
func (s *Service) Settings(context.Context) (domain.Settings, domain.HostPath, string, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	settings, version, err := s.d.Store.LoadSettingsVersion()
	if err != nil {
		return domain.Settings{}, domain.HostPath{}, "", err
	}
	return settings, settings.StorageDir(s.d.Store.ConfigDir()), version, nil
}

// ReplaceSettings replaces Cago's own settings and returns their new
// version. Their storage must stay where it is (StorageChangeError):
// MoveStorage moves it. Naming the configuration directory is the same as
// leaving the storage unset. A caller that read the settings at version
// fails with ConfigChangedError if they changed since; an empty version is
// not checked.
func (s *Service) ReplaceSettings(_ context.Context, settings domain.Settings, version string) (string, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	current, now, err := s.d.Store.LoadSettingsVersion()
	if err != nil {
		return "", err
	}
	if err := checkVersion(SettingsConfig, "", version, now); err != nil {
		return "", err
	}
	configDir := s.d.Store.ConfigDir()
	storage, asked := current.StorageDir(configDir), settings.StorageDir(configDir)
	if !asked.Equal(storage) {
		return "", &StorageChangeError{Storage: storage, Asked: asked}
	}
	settings.Storage = current.Storage
	return s.d.Store.SaveSettings(settings)
}
