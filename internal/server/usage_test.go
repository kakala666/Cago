// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func summaryOf(t *testing.T, e env, name string) *cagov1.MachineSummary {
	t.Helper()
	resp, err := e.client.ListMachines(t.Context(), &cagov1.ListMachinesRequest{})
	assert.NilError(t, err)
	for _, m := range resp.GetMachines() {
		if m.GetName() == name {
			return m
		}
	}
	t.Fatalf("%s is not listed", name) //nolint:forbidigo // nothing to check without it
	return nil
}

func TestListMachines_StartedAndDiskUsed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	started := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	e.runtime.SetUsage(name, app.MachineUsage{Started: started, Disk: 7 << 30})

	m := summaryOf(t, e, "work")
	assert.Assert(t, m.StartedUnix == nil, "not running: not started")
	assert.Equal(t, m.GetDiskUsed(), int64(7<<30))

	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	m = summaryOf(t, e, "work")
	assert.Equal(t, m.GetStartedUnix(), started.Unix())

	e.runtime.FailUsage(errors.New("permission denied"))
	m = summaryOf(t, e, "work")
	assert.Assert(t, m.StartedUnix == nil && m.DiskUsed == nil, "unknown, not 0: %v", m)
}

func TestSnapshots_WithNotes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	stopped(t, e, "work")

	resp, err := e.client.CreateSnapshot(ctx, &cagov1.CreateSnapshotRequest{Machine: "work", Snapshot: "Clean", Note: " fresh "})
	assert.NilError(t, err)
	assert.Assert(t, proto.Equal(resp.GetSnapshot(), &cagov1.Snapshot{Name: "clean", Note: "fresh"}), "%v", resp)

	list, err := e.client.ListSnapshots(ctx, &cagov1.ListSnapshotsRequest{Machine: "work"})
	assert.NilError(t, err)
	assert.Equal(t, len(list.GetSnapshots()), 1)
	assert.Equal(t, list.GetSnapshots()[0].GetNote(), "fresh")

	_, err = e.client.CreateSnapshot(ctx, &cagov1.CreateSnapshotRequest{Machine: "work", Snapshot: "s2", Note: "a\tb"})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.InvalidArgument)
	assert.Equal(t, info.GetReason(), "control-char")
	assert.Equal(t, info.GetMetadata()["field"], "note")
}

func TestSnapshots_ANoteNotSaved(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	stopped(t, e, "work")
	assert.NilError(t, os.Mkdir(filepath.Join(e.store.ConfigDir().String(), "machines", "work", "snapshot-notes.json"), 0o700))

	_, err := e.client.CreateSnapshot(t.Context(), &cagov1.CreateSnapshotRequest{Machine: "work", Snapshot: "clean", Note: "fresh"})

	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.Internal)
	assert.Equal(t, info.GetReason(), "snapshot-note")
	assert.DeepEqual(t, info.GetMetadata(), map[string]string{"machine": "work", "snapshot": "clean"})
}

func TestListSnapshots_OfAMachineNeverStarted(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, err := e.client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)

	list, err := e.client.ListSnapshots(t.Context(), &cagov1.ListSnapshotsRequest{Machine: "work"})

	assert.NilError(t, err, "none, rather than not-found")
	assert.Equal(t, len(list.GetSnapshots()), 0)
}

// stopped creates the named Machine, starts and stops it: it has a disk.
func stopped(t *testing.T, e env, name string) {
	t.Helper()
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: name})
	assert.NilError(t, err)
	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: name})
	assert.NilError(t, err)
	_, err = e.client.StopMachine(ctx, &cagov1.StopMachineRequest{Name: name})
	assert.NilError(t, err)
}
