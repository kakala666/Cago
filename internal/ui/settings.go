// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"strings"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/config"
)

// Settings are Cago's own settings as the settings page shows them.
type Settings struct {
	// ImageMirrors are base URLs tried before GitHub to download images.
	ImageMirrors []string `json:"imageMirrors"`
	// StorageDir is where the images and the Machines' disks are kept.
	StorageDir string `json:"storageDir"`
	// Version is the version the settings are at, to save with; "" from a
	// cagod that has none: saves are not checked.
	Version string `json:"version"`
}

// FolderPicker asks the user for a folder, or a file, with the system's
// dialog, titled title and opened at start. It returns "" when the user
// cancels. cmd/cago-ui implements it with Wails.
type FolderPicker interface {
	ChooseFolder(title, start string) (string, error)
	ChooseFile(title, start string) (string, error)
}

// SettingsService serves Cago's own settings.
type SettingsService struct {
	b      *Backend
	folder FolderPicker
	disks  storageDisks
}

// NewSettingsService returns the settings service on b, choosing folders
// with folder.
func NewSettingsService(b *Backend, folder FolderPicker) *SettingsService {
	return &SettingsService{b: b, folder: folder, disks: systemDisks()}
}

// Get returns the settings.
func (s *SettingsService) Get(ctx context.Context) (Settings, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return Settings{}, err
	}
	resp, err := c.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	if err != nil {
		return Settings{}, s.b.uiError(err)
	}
	settings, err := config.ParseSettings([]byte(resp.GetYaml()))
	if err != nil {
		return Settings{}, s.b.uiError(err)
	}
	mirrors := settings.ImageMirrors
	if mirrors == nil {
		mirrors = []string{}
	}
	return Settings{ImageMirrors: mirrors, StorageDir: resp.GetStorageDir(), Version: resp.GetVersion()}, nil
}

// SetImageMirrors replaces the image mirrors, in order, if the settings are
// still at version, the one the mirrors were read at (code config-changed
// if not; "" not to check), and returns the version they are at now. Blank
// entries are left out. cagod checks them: an invalid one fails with its
// field path, imageMirrors[i], counting the entries kept.
func (s *SettingsService) SetImageMirrors(ctx context.Context, mirrors []string, version string) (string, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return "", err
	}
	resp, err := c.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	if err != nil {
		return "", s.b.uiError(err)
	}
	settings, err := config.ParseSettings([]byte(resp.GetYaml()))
	if err != nil {
		return "", s.b.uiError(err)
	}
	settings.ImageMirrors = nil
	for _, m := range mirrors {
		if m = strings.TrimSpace(m); m != "" {
			settings.ImageMirrors = append(settings.ImageMirrors, m)
		}
	}
	// Written into settings.yaml as the user wrote it, changed only there.
	data, err := config.EditSettings([]byte(resp.GetYaml()), settings)
	if err != nil {
		return "", s.b.uiError(err)
	}
	// The other settings are those read just now; version, the one the
	// mirrors were read at, checks that none changed since.
	applied, err := c.ApplySettings(ctx, &cagov1.ApplySettingsRequest{Yaml: string(data), Version: version})
	if err != nil {
		return "", s.b.uiError(err)
	}
	return applied.GetVersion(), nil
}

// MoveStorage moves the images and the Machines' disks to dir, which takes
// as long as copying them when dir is on another disk, and returns the
// settings after. Every Machine must be stopped (code machines-running).
func (s *SettingsService) MoveStorage(ctx context.Context, dir string) (Settings, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return Settings{}, err
	}
	if _, err := c.MoveStorage(ctx, &cagov1.MoveStorageRequest{Dir: dir}); err != nil {
		return Settings{}, s.b.uiError(err)
	}
	return s.Get(ctx)
}

// ChooseStorageDir asks the user for a folder to move the storage to,
// starting where it is now. It returns "" when the user cancels.
func (s *SettingsService) ChooseStorageDir(ctx context.Context) (string, error) {
	current, err := s.Get(ctx)
	if err != nil {
		return "", err
	}
	dir, err := s.folder.ChooseFolder(s.b.printer().T("settings.choose-storage"), current.StorageDir)
	if err != nil {
		return "", s.b.uiError(err)
	}
	return dir, nil
}
