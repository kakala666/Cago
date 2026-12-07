// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

func TestMachineConfig_SaveChecksTheVersion(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	ctx := t.Context()
	read, err := r.s.Config(ctx, "work")
	assert.NilError(t, err)
	assert.Assert(t, read.Version != "")
	text := strings.Replace(read.YAML, "cpus: 4", "cpus: 2", 1)

	result, err := r.s.SaveConfig(ctx, "work", text, read.Version)
	assert.NilError(t, err)
	saved := result.Version
	assert.Assert(t, saved != read.Version)
	again, err := r.s.Config(ctx, "work")
	assert.NilError(t, err)
	assert.Equal(t, again.Version, saved, "the version to save at next")

	// The CLI sets a Secret meanwhile: the text from before lacks its name.
	_, err = r.d.Client.SetSecret(ctx, &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "work"}}, Name: "TOKEN", Value: "v",
	})
	assert.NilError(t, err)
	_, err = r.s.SaveConfig(ctx, "work", text, saved)
	e := uiError(t, err)
	assert.DeepEqual(t, *e, ui.ServiceError{
		Code:    ui.CodeConfigChanged,
		Message: "work was changed elsewhere after you opened it. Reload it and make your changes again.",
	})
	assert.Assert(t, strings.Contains(r.yamlOf(t, "work"), "TOKEN"), "the Secret stays")
}

func TestMachineConfig_ConflictInChinese(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.Chinese)
	read, err := r.s.Config(t.Context(), "work")
	assert.NilError(t, err)
	_, err = r.d.Client.ApplyMachineConfig(t.Context(), &cagov1.ApplyMachineConfigRequest{Yaml: read.YAML + "workdir: /work/app\n"})
	assert.NilError(t, err)

	_, err = r.s.SaveConfig(t.Context(), "work", read.YAML, read.Version)

	e := uiError(t, err)
	assert.Equal(t, e.Code, ui.CodeConfigChanged)
	assert.Equal(t, e.Message, "work 在你打开之后被别处修改过。请重新加载，再改一次。")
}

func TestSettings_SaveChecksTheVersion(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	s := ui.NewSettingsService(connect(t, d, i18n.English), &picker{})
	read, err := s.Get(ctx)
	assert.NilError(t, err)
	assert.Assert(t, read.Version != "")

	saved, err := s.SetImageMirrors(ctx, []string{"https://a.example/"}, read.Version)
	assert.NilError(t, err)
	assert.Assert(t, saved != read.Version)

	_, err = s.SetImageMirrors(ctx, []string{"https://b.example/"}, read.Version)
	e := uiError(t, err)
	assert.Equal(t, e.Code, ui.CodeConfigChanged)
	assert.Equal(t, e.Message, "The settings were changed elsewhere after you opened them. Reload them and make your changes again.")
	got, err := s.Get(ctx)
	assert.NilError(t, err)
	assert.DeepEqual(t, got.ImageMirrors, []string{"https://a.example/"})
	assert.Equal(t, got.Version, saved)
}

func TestWatch_ConfigurationChanges(t *testing.T) {
	t.Parallel()
	d := stoppedWork(t)
	ctx := t.Context()
	rec := watch(t, connect(t, d, i18n.English))

	got, err := d.Client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	applied, err := d.Client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: got.GetYaml()})
	assert.NilError(t, err)
	assert.DeepEqual(t, rec.next(t), ui.Event(ui.MachineConfigEvent{Machine: "work", Version: applied.GetVersion()}))

	for _, step := range []struct {
		op     func() error
		change ui.Change
	}{
		{func() error {
			_, err := d.Client.CreateSnapshot(ctx, &cagov1.CreateSnapshotRequest{Machine: "work", Snapshot: "clean"})
			return err
		}, ui.ChangeCreated},
		{func() error {
			_, err := d.Client.RestoreSnapshot(ctx, &cagov1.RestoreSnapshotRequest{Machine: "work", Snapshot: "clean"})
			return err
		}, ui.ChangeRestored},
		{func() error {
			_, err := d.Client.DeleteSnapshot(ctx, &cagov1.DeleteSnapshotRequest{Machine: "work", Snapshot: "clean"})
			return err
		}, ui.ChangeDeleted},
	} {
		assert.NilError(t, step.op())
		assert.DeepEqual(t, rec.next(t), ui.Event(ui.SnapshotEvent{Machine: "work", Snapshot: "clean", Change: step.change}))
	}

	_, err = d.Client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "team"})
	assert.NilError(t, err)
	created, ok := rec.next(t).(ui.IdentityEvent)
	assert.Assert(t, ok)
	assert.Equal(t, created.Identity, "team")
	assert.Equal(t, created.Change, ui.ChangeCreated)
	set, err := d.Client.SetSecret(ctx, &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Identity{Identity: "team"}}, Name: "KEY", Value: "v",
	})
	assert.NilError(t, err)
	assert.DeepEqual(t, rec.next(t), ui.Event(ui.IdentityEvent{Identity: "team", Change: ui.ChangeModified, Version: set.GetVersion()}))
	_, err = d.Client.DeleteIdentity(ctx, &cagov1.DeleteIdentityRequest{Name: "team"})
	assert.NilError(t, err)
	assert.DeepEqual(t, rec.next(t), ui.Event(ui.IdentityEvent{Identity: "team", Change: ui.ChangeDeleted}))
}
