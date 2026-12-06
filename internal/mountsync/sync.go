// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package mountsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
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
	// Mounts are the synced Mounts.
	Mounts []Settings
	// StateDir holds Mutagen's state and the status file.
	StateDir string
	Machine  Machine
	// Log receives Mutagen's log; nil discards it.
	Log io.Writer
}

const (
	// settingsLabel holds a digest of the Settings a session was created
	// with: other Settings need a new session.
	settingsLabel = "cago-settings"
	// retryDelay paces attempts to create the sessions while the Machine
	// cannot be reached.
	retryDelay = 2 * time.Second
	// statusInterval paces status writes while Mutagen reports progress.
	statusInterval = 200 * time.Millisecond
	// flushTimeout bounds the last cycle when the sync stops.
	flushTimeout = 10 * time.Second
)

// Run keeps the Mounts in sync until ctx is done, writing their status into
// StateDir. A Mount's sync that already exists for the same Settings carries
// on where it stopped; otherwise the Machine's copy is emptied and filled
// from the host's, which is the authority, as a Mount's host directory is.
// The sync of a Mount no longer listed ends.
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

	digests := make([]string, len(opts.Mounts))
	status := Status{Started: time.Now()}
	for i, m := range opts.Mounts {
		if digests[i], err = settingsDigest(m); err != nil {
			return err
		}
		status.Mounts = append(status.Mounts, MountStatus{Guest: m.Guest, State: "starting"})
	}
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
		err := ensureSessions(ctx, manager, opts, digests)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		for i := range status.Mounts {
			status.Mounts[i].State, status.Mounts[i].Error = "connecting", err.Error()
		}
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
			ready := true
			for _, state := range states {
				i := slices.Index(digests, state.Session.Labels[settingsLabel])
				if i < 0 {
					continue
				}
				describe(&status.Mounts[i], state)
				ready = ready && state.SuccessfulCycles > 0
			}
			status.Ready = ready && len(states) == len(opts.Mounts)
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

// ensureSessions keeps the existing sessions made for these Settings, ends
// the others, and creates the missing ones, each starting from the host's
// copy.
func ensureSessions(ctx context.Context, manager *synchronization.Manager, opts Options, digests []string) error {
	_, states, err := manager.List(ctx, &selection.Selection{All: true}, 0)
	if err != nil {
		return err
	}
	kept := map[string]bool{}
	var ended []string
	for _, state := range states {
		digest := state.Session.Labels[settingsLabel]
		if slices.Contains(digests, digest) && !kept[digest] {
			kept[digest] = true
			continue
		}
		ended = append(ended, state.Session.Identifier)
	}
	if len(ended) > 0 {
		if err := manager.Terminate(ctx, &selection.Selection{Specifications: ended}, ""); err != nil {
			return fmt.Errorf("ending a previous sync: %w", err)
		}
	}
	for i, m := range opts.Mounts {
		if kept[digests[i]] {
			continue
		}
		if err := opts.Machine.reset(ctx, m.Guest); err != nil {
			return fmt.Errorf("preparing %s in the machine: %w", m.Guest, err)
		}
		alpha := &urlpkg.URL{Kind: urlpkg.Kind_Synchronization, Protocol: urlpkg.Protocol_Local, Path: m.Host}
		beta := opts.Machine.url(m.Guest)
		_, err = manager.Create(ctx, alpha, beta, configuration(m),
			&synchronization.Configuration{}, &synchronization.Configuration{},
			fmt.Sprintf("mount%d", i), map[string]string{settingsLabel: digests[i]}, false, "")
		if err != nil {
			return err
		}
		kept[digests[i]] = true
	}
	return nil
}

// configuration is how Mutagen syncs a Mount: both ways without ever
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

// describe updates a Mount's status from Mutagen's state of its session.
func describe(status *MountStatus, state *synchronization.State) {
	status.State = state.Status.Description()
	status.Error = state.LastError
	status.Conflicts = status.Conflicts[:0]
	for _, c := range state.Conflicts {
		status.Conflicts = append(status.Conflicts, c.Root)
	}
	status.Problems = status.Problems[:0]
	status.Progress = ""
	status.ReceivedFiles, status.ExpectedFiles = 0, 0
	for _, e := range []*synchronization.EndpointState{state.AlphaState, state.BetaState} {
		if e == nil {
			continue
		}
		if p := e.StagingProgress; p != nil && p.ExpectedFiles > 0 {
			status.Progress = fmt.Sprintf("%d/%d files", p.ReceivedFiles, p.ExpectedFiles)
			status.ReceivedFiles, status.ExpectedFiles = p.ReceivedFiles, p.ExpectedFiles
		}
		for _, p := range append(e.ScanProblems, e.TransitionProblems...) {
			status.Problems = append(status.Problems, p.Path+": "+p.Error)
		}
	}
}
