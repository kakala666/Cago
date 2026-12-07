// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

func serviceError(t *testing.T, err error) *ui.ServiceError {
	t.Helper()
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	return uiErr
}

// The plan is cagod's: the UI passes it on.
func TestPlanStorageMove_AsCagodPlansIt(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewSettingsService(connect(t, d, i18n.English), &picker{})
	current, err := s.Get(t.Context())
	assert.NilError(t, err)
	d.Runtime.SetStoragePlan(app.StorageMovePlan{Size: 3 << 20, Measured: true}, nil)
	to := filepath.Join(t.TempDir(), "CagoData")

	got, err := s.PlanStorageMove(t.Context(), to)

	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.StorageMove{From: current.StorageDir, To: to, Planned: true, Size: 3 << 20, Measured: true})
	assert.Equal(t, len(d.Runtime.Moves()), 0, "nothing moved")
}

// A folder cagod refuses is refused with its reason, in the UI's language.
func TestPlanStorageMove_Refused(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewSettingsService(connect(t, d, i18n.Chinese), &picker{})
	to := filepath.Join(t.TempDir(), "CagoData")
	toPath, err := domain.ParseHostPath(to)
	assert.NilError(t, err)
	d.Runtime.SetStoragePlan(app.StorageMovePlan{}, &domain.StorageMoveError{
		Reason: domain.StorageMoveNoSpace, Target: toPath, Needed: 3 << 30, Free: 512 << 20,
	})

	_, err = s.PlanStorageMove(t.Context(), to)

	uiErr := serviceError(t, err)
	assert.Equal(t, uiErr.Code, ui.CodeStorageNoSpace)
	assert.Equal(t, uiErr.Message, "要复制约 3.0 GiB，但 "+to+" 所在的盘只剩 512.0 MiB 可用空间。")
}

func TestPlanStorageMove_Canceled(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewSettingsService(connect(t, d, i18n.English), &picker{})
	_, err := s.Get(t.Context()) // connected
	assert.NilError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = s.PlanStorageMove(ctx, filepath.Join(t.TempDir(), "CagoData"))

	assert.Equal(t, serviceError(t, err).Code, ui.CodeCanceled)
}

// noPlanCagod is a cagod from before PlanStorageMove.
type noPlanCagod struct {
	cagov1.CagoServiceClient
}

func (noPlanCagod) PlanStorageMove(context.Context, *cagov1.PlanStorageMoveRequest, ...grpc.CallOption) (*cagov1.PlanStorageMoveResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unknown method PlanStorageMove")
}

// An older cagod cannot plan: the move is confirmed all the same, without
// knowing whether it renames or copies.
func TestPlanStorageMove_FromAnOlderCagod(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewSettingsService(connectTo(t, noPlanCagod{d.Client}), &picker{})
	current, err := s.Get(t.Context())
	assert.NilError(t, err)
	to := filepath.Join(t.TempDir(), "CagoData")

	got, err := s.PlanStorageMove(t.Context(), to)

	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.StorageMove{From: current.StorageDir, To: to})
}
