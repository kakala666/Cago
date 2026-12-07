// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// picker is a FolderPicker that answers with dir, or file, and records what
// it was asked.
type picker struct {
	dir, file, title, start string
	err                     error
}

func (p *picker) ChooseFolder(title, start string) (string, error) {
	p.title, p.start = title, start
	return p.dir, p.err
}

func (p *picker) ChooseFile(title, start string) (string, error) {
	p.title, p.start = title, start
	return p.file, p.err
}

func TestSettings_ReadAndSaveImageMirrors(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	s := ui.NewSettingsService(connect(t, d, i18n.English), &picker{})

	got, err := s.Get(ctx)
	assert.NilError(t, err)
	assert.Assert(t, got.ImageMirrors != nil, "an empty list, not null, for the frontend")
	assert.Equal(t, len(got.ImageMirrors), 0)
	assert.Assert(t, filepath.IsAbs(got.StorageDir), "the configuration directory by default: %q", got.StorageDir)

	mirrors := []string{"https://mirror.example/cago/", "http://lan.example/c"}
	_, err = s.SetImageMirrors(ctx, mirrors, "")
	assert.NilError(t, err)
	got, err = s.Get(ctx)
	assert.NilError(t, err)
	assert.DeepEqual(t, got.ImageMirrors, mirrors)

	// Blank lines of the form are not mirrors.
	_, err = s.SetImageMirrors(ctx, []string{" https://a.example/ ", "", "  "}, "")
	assert.NilError(t, err)
	got, err = s.Get(ctx)
	assert.NilError(t, err)
	assert.DeepEqual(t, got.ImageMirrors, []string{"https://a.example/"})
}

func TestSettings_SavingMirrorsKeepsTheTextAsWritten(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	s := ui.NewSettingsService(connect(t, d, i18n.English), &picker{})
	text := "apiVersion: cago/v1\nkind: Settings\n# the office's first\nimageMirrors:\n  - 'https://a.example/' # fast\n"
	_, err := d.Client.ApplySettings(ctx, &cagov1.ApplySettingsRequest{Yaml: text})
	assert.NilError(t, err)

	_, err = s.SetImageMirrors(ctx, []string{"https://a.example/", "https://b.example/"}, "")

	assert.NilError(t, err)
	got, err := d.Client.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	assert.Equal(t, got.GetYaml(), text+"  - https://b.example/\n")
}

func TestSettings_InvalidMirrorNamesItsField(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewSettingsService(connect(t, d, i18n.Chinese), &picker{})

	_, err := s.SetImageMirrors(t.Context(), []string{"https://ok.example/", "ftp://bad.example/"}, "")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "image-mirror")
	assert.Equal(t, uiErr.Field, "imageMirrors[1]")
	assert.Equal(t, uiErr.Message, "镜像站地址 ftp://bad.example/ 无效：请使用 http 或 https 的基础地址，例如 https://mirror.example/cago/")
}

func TestSettings_MoveStorage(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	s := ui.NewSettingsService(connect(t, d, i18n.English), &picker{})
	big := filepath.Join(t.TempDir(), "CagoData")

	got, err := s.MoveStorage(ctx, big)
	assert.NilError(t, err)
	assert.Equal(t, got.StorageDir, big)
	assert.Equal(t, len(d.Runtime.Moves()), 1)
}

func TestSettings_MoveStorageWhileMachinesRun(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	for _, name := range []string{"work", "play"} {
		_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: name})
		assert.NilError(t, err)
		_, err = d.Client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: name})
		assert.NilError(t, err)
	}
	s := ui.NewSettingsService(connect(t, d, i18n.Chinese), &picker{})

	_, err := s.MoveStorage(ctx, filepath.Join(t.TempDir(), "CagoData"))

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "machines-running")
	assert.Equal(t, uiErr.Message, "请先停止这些机器：play, work")
	assert.Equal(t, len(d.Runtime.Moves()), 0)
}

func TestSettings_ChooseStorageDir(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	p := &picker{dir: `D:\CagoData`}
	s := ui.NewSettingsService(connect(t, d, i18n.English), p)
	current, err := s.Get(t.Context())
	assert.NilError(t, err)

	dir, err := s.ChooseStorageDir(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, dir, `D:\CagoData`)
	assert.Equal(t, p.title, "Choose where to keep images and machine disks")
	assert.Equal(t, p.start, current.StorageDir, "opens where the storage is")

	// Canceled: no folder, no error.
	p.dir = ""
	dir, err = s.ChooseStorageDir(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, dir, "")
}
