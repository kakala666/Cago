// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// Images and Machines' disks stay in the configuration directory unless the
// settings put them elsewhere.
func TestSettings_StorageDir(t *testing.T) {
	t.Parallel()
	config, err := domain.ParseHostPath(`C:\Users\me\.cago`)
	assert.NilError(t, err)
	assert.Equal(t, domain.Settings{}.StorageDir(config), config)

	big, err := domain.ParseHostPath(`D:\CagoData`)
	assert.NilError(t, err)
	assert.Equal(t, domain.Settings{Storage: big}.StorageDir(config), big)
}

func TestParseImageMirror(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"https://mirror.example/cago/", "http://10.0.0.2:8080/releases"} {
		m, err := domain.ParseImageMirror(ok)
		assert.NilError(t, err, ok)
		assert.Equal(t, m, ok)
	}
	for _, bad := range []string{"", "mirror.example/cago", "ftp://mirror.example/", "https://", "https://mirror.example/?a=b"} {
		_, err := domain.ParseImageMirror(bad)
		var mirrorErr *domain.ImageMirrorError
		assert.Assert(t, errors.As(err, &mirrorErr), "%q: got %v", bad, err)
	}
}
