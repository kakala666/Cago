// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package workspacesync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mutagen-io/mutagen/pkg/logging"
	"github.com/mutagen-io/mutagen/pkg/selection"
	"github.com/mutagen-io/mutagen/pkg/synchronization"
	"github.com/mutagen-io/mutagen/pkg/synchronization/core"
	"github.com/mutagen-io/mutagen/pkg/synchronization/core/ignore"
	_ "github.com/mutagen-io/mutagen/pkg/synchronization/protocols/local" // the host side
	urlpkg "github.com/mutagen-io/mutagen/pkg/url"
)

// Machine is the side of the sync inside the Machine.
type Machine interface {
	// reset empties dir in the Machine, creating it if needed.
	reset(ctx context.Context, dir string) error
	// url returns where dir is in the Machine, for Mutagen.
	url(dir string) *urlpkg.URL
	// register makes Mutagen reach the Machine this way.
	register()
}

// LocalMachine is a "Machine" that is this host: the guest path is a local
// directory. For tests.
type LocalMachine struct{}

func (LocalMachine) reset(_ context.Context, dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

func (LocalMachine) url(dir string) *urlpkg.URL {
	return &urlpkg.URL{Kind: urlpkg.Kind_Synchronization, Protocol: urlpkg.Protocol_Local, Path: dir}
}

func (LocalMachine) register() {}

// Options configure Run.
type Options struct {
	Settings Settings
	// StateDir holds Mutagen's state and the status file.
	StateDir string
	Machine  Machine
	// Log receives Mutagen's log; nil discards it.
	Log io.Writer
}

const (
	sessionName = "workspace"
	// settingsLabel holds a digest of the Settings a session was created
	// with: other Settings need a new session.
	settingsLabel = "cago-settings"
	// retryDelay paces attempts to create the session while the Machine
	// cannot be reached.
	retryDelay = 2 * time.Second
	// statusInterval paces status writes while Mutagen reports progress.
	statusInterval = 200 * time.Millisecond
	// flushTimeout bounds the last cycle when the sync stops.
	flushTimeout = 10 * time.Second
)

// Run keeps the Workspace in sync until ctx is done, writing its status into
// StateDir. A sync that already exists for the same Settings carries on where
// it stopped; otherwise the Machine's copy is emptied and filled from the
// host's, which is the authority, as a Mount's host directory is.
//
// Mutagen keeps process-wide state: one Run per process.
func Run(ctx context.Context, opts Options) error {
	dataDir, err := filepath.Abs(filepath.Join(opts.StateDir, mutagenDir))
	if err != nil {
		return err
	}
	if err := os.Setenv("MUTAGEN_DATA_DIRECTORY", dataDir); err != nil {
		return err
	}
	logOut := opts.Log
	if logOut == nil {
		logOut = io.Discard
	}
	logger := logging.NewLogger(logging.LevelInfo, logOut)
	opts.Machine.register()

	status := Status{Started: time.Now(), State: "starting"}
	var reported string
	// report writes the status when it changed; Updated tells how long the
	// sync has been making no progress.
	report := func() error {
		status.Updated = time.Time{}
		content, err := json.Marshal(status)
		if err != nil {
			return err
		}
		if string(content) == reported {
			return nil
		}
		reported = string(content)
		status.Updated = time.Now()
		return WriteStatus(opts.StateDir, status)
	}
	if err := report(); err != nil {
		return err
	}

	manager, err := synchronization.NewManager(logger)
	if err != nil {
		return fmt.Errorf("starting the sync engine: %w", err)
	}
	defer manager.Shutdown()

	all := &selection.Selection{All: true}
	for {
		err := ensureSession(ctx, manager, opts)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		status.State, status.Error = "connecting", err.Error()
		if err := report(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(retryDelay):
		}
	}

	// Once stopped, one last cycle carries the latest changes across while
	// the Machine is still reachable.
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
		defer cancel()
		if err := manager.Flush(flushCtx, all, "", false); err != nil {
			logger.Warnf("The last cycle before stopping failed: %v", err)
		}
	}()

	var index uint64
	for {
		next, states, err := manager.List(ctx, all, index)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("reading the sync state: %w", err)
		}
		index = next
		if len(states) > 0 {
			describe(&status, states[0])
			if err := report(); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(statusInterval):
		}
	}
}

// ensureSession keeps the existing session if it was made for these Settings,
// otherwise replaces it with a new one starting from the host's copy.
func ensureSession(ctx context.Context, manager *synchronization.Manager, opts Options) error {
	digest, err := settingsDigest(opts.Settings)
	if err != nil {
		return err
	}
	all := &selection.Selection{All: true}
	_, states, err := manager.List(ctx, all, 0)
	if err != nil {
		return err
	}
	if len(states) == 1 && states[0].Session.Labels[settingsLabel] == digest {
		return nil
	}
	if len(states) > 0 {
		if err := manager.Terminate(ctx, all, ""); err != nil {
			return fmt.Errorf("ending the previous sync: %w", err)
		}
	}
	if err := opts.Machine.reset(ctx, opts.Settings.Guest); err != nil {
		return fmt.Errorf("preparing %s in the machine: %w", opts.Settings.Guest, err)
	}
	alpha := &urlpkg.URL{Kind: urlpkg.Kind_Synchronization, Protocol: urlpkg.Protocol_Local, Path: opts.Settings.Host}
	beta := opts.Machine.url(opts.Settings.Guest)
	_, err = manager.Create(ctx, alpha, beta, configuration(opts.Settings),
		&synchronization.Configuration{}, &synchronization.Configuration{},
		sessionName, map[string]string{settingsLabel: digest}, false, "")
	return err
}

// configuration is how Mutagen syncs a Workspace: both ways without ever
// overwriting a change made on both sides, or, for a read-only Mount, as a
// mirror of the host's copy.
func configuration(s Settings) *synchronization.Configuration {
	mode := core.SynchronizationMode_SynchronizationModeTwoWaySafe
	if !s.Writable {
		mode = core.SynchronizationMode_SynchronizationModeOneWayReplica
	}
	return &synchronization.Configuration{
		SynchronizationMode: mode,
		IgnoreSyntax:        ignore.Syntax_SyntaxMutagen,
		Ignores:             s.Ignores,
	}
}

// settingsDigest identifies Settings in a session label (at most 63
// characters of [A-Za-z0-9._-]).
func settingsDigest(s Settings) (string, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16]), nil
}

// describe updates status from Mutagen's state of the session.
func describe(status *Status, state *synchronization.State) {
	status.State = state.Status.Description()
	status.Error = state.LastError
	if state.SuccessfulCycles > 0 {
		status.Ready = true
	}
	status.Conflicts = status.Conflicts[:0]
	for _, c := range state.Conflicts {
		status.Conflicts = append(status.Conflicts, c.Root)
	}
	status.Problems = status.Problems[:0]
	status.Progress = ""
	for _, e := range []*synchronization.EndpointState{state.AlphaState, state.BetaState} {
		if e == nil {
			continue
		}
		if p := e.StagingProgress; p != nil && p.ExpectedFiles > 0 {
			status.Progress = fmt.Sprintf("%d/%d files", p.ReceivedFiles, p.ExpectedFiles)
		}
		for _, p := range append(e.ScanProblems, e.TransitionProblems...) {
			status.Problems = append(status.Problems, p.Path+": "+p.Error)
		}
	}
}
