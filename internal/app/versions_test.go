// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"sync"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func TestReplaceMachine_ChecksTheVersionItWasReadAt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))

	m, v1, err := h.svc.GetMachine(ctx, "work")
	assert.NilError(t, err)
	assert.Assert(t, v1 != "")
	m.DisplayName = "first"
	v2, err := h.svc.ReplaceMachine(ctx, m, nil, v1)
	assert.NilError(t, err, "the version it was read at")
	assert.Assert(t, v2 != v1)
	_, current, _ := h.svc.GetMachine(ctx, "work")
	assert.Equal(t, current, v2, "the version returned is the one saved")

	m.DisplayName = "second"
	_, err = h.svc.ReplaceMachine(ctx, m, nil, v1)
	var changed *app.ConfigChangedError
	assert.Assert(t, errors.As(err, &changed), "got %v", err)
	assert.DeepEqual(t, *changed, app.ConfigChangedError{Kind: app.MachineConfig, Name: "work"})
	got, _, _ := h.svc.GetMachine(ctx, "work")
	assert.Equal(t, got.DisplayName, "first", "nothing saved")

	m.DisplayName = "unchecked"
	_, err = h.svc.ReplaceMachine(ctx, m, nil, "")
	assert.NilError(t, err, "no version: saved without checking, as before")
}

func TestReplaceIdentity_ChecksTheVersionItWasReadAt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateIdentity(ctx, "team"))

	id, v1, err := h.svc.GetIdentity(ctx, "team")
	assert.NilError(t, err)
	id.Git.UserName = "first"
	v2, err := h.svc.ReplaceIdentity(ctx, id, nil, v1)
	assert.NilError(t, err)
	assert.Assert(t, v2 != v1)

	id.Git.UserName = "second"
	_, err = h.svc.ReplaceIdentity(ctx, id, nil, v1)
	var changed *app.ConfigChangedError
	assert.Assert(t, errors.As(err, &changed), "got %v", err)
	assert.DeepEqual(t, *changed, app.ConfigChangedError{Kind: app.IdentityConfig, Name: "team"})

	_, err = h.svc.ReplaceIdentity(ctx, id, nil, v2)
	assert.NilError(t, err)
}

func TestReplaceSettings_ChecksTheVersionItWasReadAt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()

	_, _, v1, err := h.svc.Settings(ctx)
	assert.NilError(t, err)
	v2, err := h.svc.ReplaceSettings(ctx, domain.Settings{ImageMirrors: []string{"https://a.example/"}}, nil, v1)
	assert.NilError(t, err)
	assert.Assert(t, v2 != v1)

	_, err = h.svc.ReplaceSettings(ctx, domain.Settings{ImageMirrors: []string{"https://b.example/"}}, nil, v1)
	var changed *app.ConfigChangedError
	assert.Assert(t, errors.As(err, &changed), "got %v", err)
	assert.DeepEqual(t, *changed, app.ConfigChangedError{Kind: app.SettingsConfig})
	settings, _, current, _ := h.svc.Settings(ctx)
	assert.DeepEqual(t, settings.ImageMirrors, []string{"https://a.example/"})
	assert.Equal(t, current, v2)
}

func TestSetSecret_ChangesTheVersion(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	must(h.svc.CreateIdentity(ctx, "team"))

	m, before, _ := h.svc.GetMachine(ctx, "work")
	set, err := h.svc.SetSecret(ctx, app.MachineScope("work"), "GH_TOKEN", "v")
	assert.NilError(t, err)
	assert.DeepEqual(t, set.Names, []string{"GH_TOKEN"})
	_, now, _ := h.svc.GetMachine(ctx, "work")
	assert.Equal(t, set.Version, now, "the version after the Secret was declared")

	// A save from before the Secret would drop its name: refused.
	m.DisplayName = "edited"
	_, err = h.svc.ReplaceMachine(ctx, m, nil, before)
	var changed *app.ConfigChangedError
	assert.Assert(t, errors.As(err, &changed), "got %v", err)
	assert.DeepEqual(t, must(h.store.LoadMachine(m.Name)).Layer.Secrets, []string{"GH_TOKEN"})

	// With the version SetSecret returned, it goes through.
	m.Layer.Secrets = set.Names
	_, err = h.svc.ReplaceMachine(ctx, m, nil, set.Version)
	assert.NilError(t, err)

	deleted, err := h.svc.DeleteSecret(ctx, app.MachineScope("work"), "GH_TOKEN")
	assert.NilError(t, err)
	assert.DeepEqual(t, deleted.Names, []string{})
	_, now, _ = h.svc.GetMachine(ctx, "work")
	assert.Equal(t, deleted.Version, now)

	_, idBefore, _ := h.svc.GetIdentity(ctx, "team")
	idSet, err := h.svc.SetSecret(ctx, app.IdentityScope("team"), "API_KEY", "v")
	assert.NilError(t, err)
	assert.Assert(t, idSet.Version != idBefore)
	assert.DeepEqual(t, idSet.Names, []string{"API_KEY"})
}

func TestConcurrentSaves_OnlyOneWins(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	must(h.svc.CreateIdentity(ctx, "team"))
	m, mv, _ := h.svc.GetMachine(ctx, "work")
	id, iv, _ := h.svc.GetIdentity(ctx, "team")
	_, _, sv, _ := h.svc.Settings(ctx)

	const n = 8
	results := map[string][]error{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	record := func(kind string, err error) {
		mu.Lock()
		defer mu.Unlock()
		results[kind] = append(results[kind], err)
	}
	for i := range n {
		wg.Go(func() {
			mm := m
			mm.DisplayName = string(rune('a' + i))
			_, err := h.svc.ReplaceMachine(ctx, mm, nil, mv)
			record("machine", err)
		})
		wg.Go(func() {
			ii := id
			ii.Git.UserName = string(rune('a' + i))
			_, err := h.svc.ReplaceIdentity(ctx, ii, nil, iv)
			record("identity", err)
		})
		wg.Go(func() {
			_, err := h.svc.ReplaceSettings(ctx, domain.Settings{ImageMirrors: []string{"https://" + string(rune('a'+i)) + ".example/"}}, nil, sv)
			record("settings", err)
		})
		wg.Go(func() {
			// A Secret set at the same time takes the same lock.
			_, err := h.svc.SetSecret(ctx, app.MachineScope("work"), "TOKEN_"+string(rune('A'+i)), "v")
			assert.NilError(t, err)
		})
	}
	wg.Wait()

	for kind, errs := range results {
		won := 0
		for _, err := range errs {
			var changed *app.ConfigChangedError
			switch {
			case err == nil:
				won++
			case !errors.As(err, &changed):
				t.Errorf("%s: unexpected error %v", kind, err)
			}
		}
		if kind == "machine" {
			// The Secrets may all come first: then every save loses.
			assert.Assert(t, won <= 1, "%s: %d saves of the same version won", kind, won)
		} else {
			assert.Equal(t, won, 1, "%s: %d saves of the same version won", kind, won)
		}
	}
	assert.Equal(t, len(results["settings"]), n)
	got := must(h.store.LoadMachine(m.Name))
	if len(got.Layer.Secrets) != n {
		// A save that won after some Secrets were set dropped none of
		// them: it was refused instead.
		t.Errorf("secrets lost: %v", got.Layer.Secrets)
	}
}
