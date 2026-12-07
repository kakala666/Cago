// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func TestReplaceSettings_KeepsTheStorage(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	configDir := must(domain.ParseHostPath(h.dataDir))

	// Naming the configuration directory is leaving the default.
	assert.NilError(t, errOf(h.svc.ReplaceSettings(ctx, domain.Settings{
		ImageMirrors: []string{"https://mirror.example/"}, Storage: configDir,
	}, nil, "")))
	settings, storage, _, err := h.svc.Settings(ctx)
	assert.NilError(t, err)
	assert.DeepEqual(t, settings.ImageMirrors, []string{"https://mirror.example/"})
	assert.Equal(t, settings.Storage, domain.HostPath{}, "stays unset")
	assert.Assert(t, storage.Equal(configDir))

	elsewhere := must(domain.ParseHostPath(filepath.Join(t.TempDir(), "CagoData")))
	_, err = h.svc.ReplaceSettings(ctx, domain.Settings{Storage: elsewhere}, nil, "")
	var change *app.StorageChangeError
	assert.Assert(t, errors.As(err, &change), "got %v", err)
	assert.Assert(t, change.Storage.Equal(configDir))
	assert.Assert(t, change.Asked.Equal(elsewhere))
	assert.Equal(t, len(h.runtime.Moves()), 0)
	settings, _, _, err = h.svc.Settings(ctx)
	assert.NilError(t, err)
	assert.DeepEqual(t, settings.ImageMirrors, []string{"https://mirror.example/"})
}
