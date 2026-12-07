// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/kakala666/cago/internal/domain"
)

// MachinesRunningError reports Machines that must stop first.
type MachinesRunningError struct {
	Machines []string
}

func (e *MachinesRunningError) Error() string {
	return "stop these machines first: " + strings.Join(e.Machines, ", ")
}

// MoveStorage moves the images and the Machines' disks to dir, which then
// holds them (settings.yaml's storage). No Machine may run meanwhile. Moving
// them back into the configuration directory restores the default. dir
// cannot be where they are, or inside it (*domain.StorageMoveError); the
// Runtime checks it again through links.
func (s *Service) MoveStorage(ctx context.Context, dir string) error {
	to, err := domain.ParseHostPath(dir)
	if err != nil {
		return err
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	settings, err := s.d.Store.LoadSettings()
	if err != nil {
		return err
	}
	configDir := s.d.Store.ConfigDir()
	from := settings.StorageDir(configDir)
	if err := domain.CheckStorageMove(from, to, nil); err != nil {
		return err
	}
	machines, _ := s.d.Store.ListMachines()
	var running []string
	for _, m := range machines {
		status, err := s.status(ctx, m.Name)
		if err != nil {
			return err
		}
		// One starting or stopping holds its disk as one running does.
		if status == StatusRunning || status == StatusStarting || status == StatusStopping {
			running = append(running, m.Name.String())
		}
	}
	if len(running) > 0 {
		slices.Sort(running)
		return &MachinesRunningError{Machines: running}
	}
	if err := s.d.Runtime.MoveStorage(ctx, from.String(), to.String()); err != nil {
		return fmt.Errorf("moving the storage to %s: %w", to, err)
	}
	settings.Storage = to
	if to.Equal(configDir) {
		settings.Storage = domain.HostPath{}
	}
	_, err = s.d.Store.SaveSettings(settings, nil)
	return err
}
