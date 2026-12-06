// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package workspacesync keeps a Machine's Workspace as a synchronized copy
// inside the Machine where the host cannot share the directory fast enough:
// Windows, whose QEMU has neither virtiofs nor 9p (ADR-0013). Mutagen's engine
// runs in cago-supervisor; its agent runs in the Machine.
package workspacesync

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

// Settings describe a Machine's Workspace sync. cagod writes them into the
// Machine's directory; cago-supervisor reads them.
type Settings struct {
	Host     string   `json:"host"`  // the Mount's host directory
	Guest    string   `json:"guest"` // its target inside the Machine
	Writable bool     `json:"writable"`
	Ignores  []string `json:"ignores,omitempty"`
}

const (
	settingsFile = "workspace-sync.json"
	statusFile   = "workspace-sync-status.json"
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

// WriteSettings stores s in dir, or removes them when s is nil.
func WriteSettings(dir string, s *Settings) error {
	path := filepath.Join(dir, settingsFile)
	if s == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeJSON(path, s)
}

// ReadSettings returns the settings stored in dir, or nil if there are none.
func ReadSettings(dir string) (*Settings, error) {
	var s Settings
	if err := readJSON(filepath.Join(dir, settingsFile), &s); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

// Status is the sync as cagod and the CLI see it.
type Status struct {
	// Started is when this run of the sync started.
	Started time.Time `json:"started"`
	// Ready is set once a full cycle has completed since the sync started.
	Ready bool `json:"ready"`
	// State is Mutagen's description of what it is doing.
	State string `json:"state"`
	// Progress counts the files being copied, while some are.
	Progress string `json:"progress,omitempty"`
	// Conflicts are the paths changed on both sides; neither is overwritten.
	Conflicts []string `json:"conflicts,omitempty"`
	// Problems are paths that could not be scanned or written.
	Problems []string `json:"problems,omitempty"`
	// Error is the last error, e.g. while connecting to the Machine.
	Error string `json:"error,omitempty"`
	// Updated is when the state last changed.
	Updated time.Time `json:"updated"`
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
// which means the sync is stuck (e.g. it cannot reach the Machine).
func WaitReady(ctx context.Context, dir string, since time.Time, stall time.Duration) (Status, error) {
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
	switch {
	case e.Status.Error != "":
		return "workspace sync is stuck: " + e.Status.Error
	case e.Status.State != "":
		return "workspace sync is stuck: " + e.Status.State
	default:
		return "workspace sync did not start"
	}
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
