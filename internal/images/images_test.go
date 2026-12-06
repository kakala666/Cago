// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package images_test

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/images"
)

var _ app.ImageResolver = images.Debian13{}

func TestDebian13_PicksTheHostArchitecture(t *testing.T) {
	t.Parallel()
	for goarch, want := range map[string]struct{ arch, file string }{
		"amd64": {"x86_64", "genericcloud-amd64"},
		"arm64": {"aarch64", "genericcloud-arm64"},
	} {
		img, err := images.Debian13{GOARCH: goarch}.Image(t.Context(), domain.GoldenImage)
		assert.NilError(t, err)
		assert.Equal(t, img.Arch, want.arch)
		assert.Assert(t, strings.Contains(img.Location, want.file), img.Location)
		assert.Assert(t, strings.HasPrefix(img.Location, "https://cloud.debian.org/"))
		assert.Assert(t, strings.HasPrefix(img.Digest, "sha512:"), "pinned and verified")
		assert.Equal(t, img.Kind, domain.MinimalImage, "Debian's image holds none of the Tools")
	}
	_, err := images.Debian13{GOARCH: "riscv64"}.Image(t.Context(), domain.GoldenImage)
	assert.ErrorContains(t, err, "riscv64")
}
