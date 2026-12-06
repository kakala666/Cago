// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// Mirrors serve the release's files under their own base URL; they are tried
// before the release itself, and the digest guards whatever they serve.
func TestImage_WithMirrors(t *testing.T) {
	t.Parallel()
	img := domain.Image{
		Location: "https://github.com/kakala666/Cago/releases/download/image-debian13-20261206/golden.qcow2",
		Path:     "image-debian13-20261206/golden.qcow2",
	}

	got := img.WithMirrors([]string{"https://mirror.example/cago/", "https://other.example/c"})

	assert.DeepEqual(t, got.Mirrors, []string{
		"https://mirror.example/cago/image-debian13-20261206/golden.qcow2",
		"https://other.example/c/image-debian13-20261206/golden.qcow2",
	})
	assert.Equal(t, got.Location, img.Location)
	assert.Equal(t, len(img.WithMirrors(nil).Mirrors), 0)

	local := domain.Image{Location: "/images/mine.qcow2"}
	assert.Equal(t, len(local.WithMirrors([]string{"https://mirror.example/"}).Mirrors), 0, "an image outside a release")
}
