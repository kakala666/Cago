// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// stoppedWork returns a cagod with Machine work, started once and stopped,
// as snapshots need.
func stoppedWork(t *testing.T) *cagodtest.Cagod {
	t.Helper()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = d.Client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = d.Client.StopMachine(ctx, &cagov1.StopMachineRequest{Name: "work"})
	assert.NilError(t, err)
	return d
}

func uiError(t *testing.T, err error) *ui.ServiceError {
	t.Helper()
	e, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "%v is a *ui.ServiceError", err)
	return e
}

func TestSnapshots_CreateListRestoreDelete(t *testing.T) {
	t.Parallel()
	d := stoppedWork(t)
	ctx := t.Context()
	s := ui.NewSnapshotService(connect(t, d, i18n.English))

	none, err := s.List(ctx, "work")
	assert.NilError(t, err)
	assert.Assert(t, none != nil, "an empty list, not null, for the frontend")
	assert.Equal(t, len(none), 0)

	assert.NilError(t, s.Create(ctx, "work", "clean"))
	assert.NilError(t, s.Create(ctx, "work", "Before-Upgrade"))
	got, err := s.List(ctx, "work")
	assert.NilError(t, err)
	// cagod's order, its names lowercased; the fake runtime records no time.
	assert.DeepEqual(t, got, []ui.Snapshot{{Name: "clean"}, {Name: "before-upgrade"}})

	assert.NilError(t, s.Restore(ctx, "work", "clean"))
	assert.NilError(t, s.Delete(ctx, "work", "clean"))
	got, err = s.List(ctx, "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got, []ui.Snapshot{{Name: "before-upgrade"}})
}

func TestSnapshots_NeedAStoppedMachine(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = d.Client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	s := ui.NewSnapshotService(connect(t, d, i18n.Chinese))

	e := uiError(t, s.Create(ctx, "work", "clean"))
	assert.Equal(t, e.Code, "machine-state")
	assert.Equal(t, e.Message, "机器 work 当前运行中，此操作需要先停止机器。")
	assert.Equal(t, e.Field, "", "not about the name the user typed")
	assert.Equal(t, uiError(t, s.Restore(ctx, "work", "clean")).Code, "machine-state")
	assert.Equal(t, uiError(t, s.Delete(ctx, "work", "clean")).Code, "machine-state")
}

func TestSnapshots_NameErrorsAreAboutTheNameField(t *testing.T) {
	t.Parallel()
	d := stoppedWork(t)
	ctx := t.Context()
	s := ui.NewSnapshotService(connect(t, d, i18n.English))

	e := uiError(t, s.Create(ctx, "work", "not ok"))
	assert.Equal(t, e.Field, "name")
	assert.Equal(t, e.Message, uiError(t, s.Create(ctx, "work", "not ok")).Message)
	assert.Assert(t, e.Message != "" && e.Code != "", "%+v", e)

	assert.NilError(t, s.Create(ctx, "work", "clean"))
	e = uiError(t, s.Create(ctx, "work", "clean"))
	assert.DeepEqual(t, *e, ui.ServiceError{Code: "already-exists", Message: "clean already exists.", Field: "name"})
}

func TestSnapshots_Missing(t *testing.T) {
	t.Parallel()
	d := stoppedWork(t)
	ctx := t.Context()
	s := ui.NewSnapshotService(connect(t, d, i18n.English))

	e := uiError(t, s.Restore(ctx, "work", "gone"))
	assert.DeepEqual(t, *e, ui.ServiceError{Code: "not-found", Message: "gone does not exist."})
	e = uiError(t, s.Delete(ctx, "work", "gone"))
	assert.DeepEqual(t, *e, ui.ServiceError{Code: "not-found", Message: "gone does not exist."})

	// A Machine that is gone, for one the user did not name.
	e = uiError(t, s.Create(ctx, "ghost", "clean"))
	assert.DeepEqual(t, *e, ui.ServiceError{Code: "not-found", Message: "ghost does not exist."})
	_, err := s.List(ctx, "ghost")
	assert.DeepEqual(t, *uiError(t, err), ui.ServiceError{Code: "not-found", Message: "ghost does not exist."})
}
