// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package images_test

import (
	"regexp"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/images"
)

var _ app.ImageResolver = images.Debian13{}

func TestDebian13_ServesCagosOwnImages(t *testing.T) {
	t.Parallel()
	for _, kind := range []domain.ImageKind{domain.GoldenImage, domain.MinimalImage} {
		for goarch, arch := range map[string]string{"amd64": "x86_64", "arm64": "aarch64"} {
			img, err := images.Debian13{GOARCH: goarch}.Image(t.Context(), kind)
			assert.NilError(t, err)
			assert.Equal(t, img.Arch, arch)
			assert.Equal(t, img.Kind, kind)
			// image-debian13-VERSION/cago-debian13-KIND-ARCH-VERSION.qcow2, as
			// .github/workflows/images.yml publishes them.
			release := regexp.MustCompile(`^https://github\.com/kakala666/Cago/releases/download/image-debian13-(\d{8})/cago-debian13-` +
				string(kind) + `-` + goarch + `-(\d{8})\.qcow2$`)
			m := release.FindStringSubmatch(img.Location)
			assert.Assert(t, len(m) == 3 && m[1] == m[2], img.Location)
			// Mirrors serve the same path under their own base URL.
			assert.Equal(t, "https://github.com/kakala666/Cago/releases/download/"+img.Path, img.Location)
			assert.Assert(t, regexp.MustCompile(`^sha512:[0-9a-f]{128}$`).MatchString(img.Digest), "pinned and verified: %s", img.Digest)
		}
	}
}

func TestDebian13_RefusesOtherArchitectures(t *testing.T) {
	t.Parallel()
	_, err := images.Debian13{GOARCH: "riscv64"}.Image(t.Context(), domain.GoldenImage)
	assert.ErrorContains(t, err, "riscv64")
}
