// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package mountsync keeps a Machine's synced Mounts (`sync: true`) as copies
// inside the Machine, synchronized both ways with the host's directories
// (ADR-0013). Mutagen's engine runs in cago-supervisor, one session per
// Mount; its agent runs in the Machine.
package mountsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// DefaultIgnores are left out of the sync both ways: dependencies and build
// output, which are many files, are rebuilt for each platform anyway (a
// Windows node_modules does not run on Linux), and each side keeps its own.
var DefaultIgnores = []string{
	"node_modules",
	".venv",
	"__pycache__",
	".pytest_cache",
	".mypy_cache",
	".tox",
	".gradle",
	".next",
	".nuxt",
	".turbo",
	"target",
}

// Settings describe the sync of one Mount. cagod writes those of a Machine's
// synced Mounts into the Machine's directory; cago-supervisor reads them.
type Settings struct {
	Host     string   `json:"host"`  // the Mount's host directory
	Guest    string   `json:"guest"` // its target inside the Machine
	Writable bool     `json:"writable"`
	Ignores  []string `json:"ignores,omitempty"`
}

const (
	settingsFile = "mounts.json"
	statusFile   = "status.json"
	mutagenDir   = "mutagen"
)

// StateDir is where a Machine's sync keeps its settings, status and state,
// inside the Machine's directory.
func StateDir(machineDir string) string {
	return filepath.Join(machineDir, "sync")
}

// Forget drops the sync's state, so that the next run starts again from the
// host's copy: for when the Machine's copy changed behind its back, as when a
// snapshot is restored.
func Forget(dir string) error {
	return os.RemoveAll(filepath.Join(dir, mutagenDir))
}

// WriteSettings stores the settings of the Machine's synced Mounts in dir,
// or removes them when there are none.
func WriteSettings(dir string, mounts []Settings) error {
	path := filepath.Join(dir, settingsFile)
	if len(mounts) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeJSON(path, mounts)
}

// ReadSettings returns the settings stored in dir, none if there are none.
func ReadSettings(dir string) ([]Settings, error) {
	var mounts []Settings
	if err := readJSON(filepath.Join(dir, settingsFile), &mounts); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return mounts, nil
}

// Status is the sync as cagod and the CLI see it.
type Status struct {
	// Started is when this run of the sync started.
	Started time.Time `json:"started"`
	// Ready is set once every Mount has completed a full cycle since the
	// sync started.
	Ready bool `json:"ready"`
	// Mounts are the synced Mounts, in the order of their Settings.
	Mounts []MountStatus `json:"mounts"`
	// Updated is when the state last changed.
	Updated time.Time `json:"updated"`
}

// MountStatus is the sync of one Mount.
type MountStatus struct {
	// Guest is the Mount's target inside the Machine.
	Guest string `json:"guest"`
	// State is Mutagen's description of what it is doing.
	State string `json:"state"`
	// Progress counts the files being copied, while some are.
	Progress string `json:"progress,omitempty"`
	// ReceivedFiles and ExpectedFiles count the files being copied, while
	// some are, as Progress says.
	ReceivedFiles uint64 `json:"receivedFiles,omitempty"`
	ExpectedFiles uint64 `json:"expectedFiles,omitempty"`
	// Conflicts are the paths changed on both sides; neither is overwritten.
	Conflicts []string `json:"conflicts,omitempty"`
	// Problems are paths that could not be scanned or written.
	Problems []string `json:"problems,omitempty"`
	// Error is the last error, e.g. while connecting to the Machine.
	Error string `json:"error,omitempty"`
}

// WriteStatus stores the status in dir.
func WriteStatus(dir string, s Status) error {
	return writeJSON(filepath.Join(dir, statusFile), s)
}

// ReadStatus returns the status stored in dir.
func ReadStatus(dir string) (Status, error) {
	var s Status
	err := readJSON(filepath.Join(dir, statusFile), &s)
	return s, err
}

// WaitReady waits until a run of the sync started since then, whose status is
// in dir, is ready. It gives up when the status has not changed for stall,
// which means the sync is stuck (e.g. it cannot reach the Machine). Each
// change of the status before it is ready goes to changed, unless it is nil.
func WaitReady(ctx context.Context, dir string, since time.Time, stall time.Duration, changed func(Status)) (Status, error) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var last Status
	lastChange := time.Now()
	for {
		status, err := ReadStatus(dir)
		if err == nil && !status.Started.Before(since) {
			if status.Ready {
				return status, nil
			}
			if !status.Updated.Equal(last.Updated) {
				last, lastChange = status, time.Now()
				if changed != nil {
					changed(status)
				}
			}
		}
		if time.Since(lastChange) > stall {
			return last, &StalledError{Status: last}
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-ticker.C:
		}
	}
}

// StalledError reports a sync that made no progress for too long.
type StalledError struct {
	Status Status
}

func (e *StalledError) Error() string {
	for _, m := range e.Status.Mounts {
		if m.Error != "" {
			return "the sync of " + m.Guest + " is stuck: " + m.Error
		}
	}
	for _, m := range e.Status.Mounts {
		if m.State != "" {
			return "the sync of " + m.Guest + " is stuck: " + m.State
		}
	}
	return "the mount sync did not start"
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
