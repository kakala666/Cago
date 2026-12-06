// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package images provides the image Machines boot from.
package images

import (
	"context"
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

// Debian13 serves Cago's Debian 13 images (ADR-0006, ADR-0014), as
// .github/workflows/images.yml builds and publishes them, pinned with their
// digests. A newer release is taken by changing release and digests.
type Debian13 struct {
	GOARCH string // the host architecture, e.g. runtime.GOARCH
}

const release = "20261206"

// digests are the sha512 digests of the release's images, by kind and GOARCH.
var digests = map[domain.ImageKind]map[string]string{
	domain.GoldenImage: {
		"amd64": "56ca350e4dce296e6f9d168d1424abf0a0ebef144392923ce9c5822ce562b343f7a3602f23f7a54862d790c65dffff730f10fb7618b980e2045534bc6ef6e59f",
		"arm64": "1f9ae16e037684e26e2dd2eb5aad7b6f34260e7dbfb50b079c6e6675dc4ff22f13c5cc4460d92dd8efe9ba0cd977536124ff7da686e5511ff4da84c21762e4a8",
	},
	domain.MinimalImage: {
		"amd64": "0648c155629d5a68f6425d6e43e412483a2f8e57014cf1f302c058a6b930fad667284aa2e26dd29b32d83ceca266bd4a5d2384cf4a22427e6dc588ffc451e041",
		"arm64": "5c1c5fe76c8d5d877e6ede8e70a95e9ad95e914ef270074d8903e201450447453359ad538871cb9556938b9d3a1d5e6355632993294ef381d02fbbc3ed6c8034",
	},
}

var arches = map[string]string{"amd64": "x86_64", "arm64": "aarch64"}

// Image returns the pinned image of the kind for the host architecture.
func (d Debian13) Image(_ context.Context, kind domain.ImageKind) (domain.Image, error) {
	arch, ok := arches[d.GOARCH]
	if !ok {
		return domain.Image{}, fmt.Errorf("no image for host architecture %s", d.GOARCH)
	}
	digest, ok := digests[kind][d.GOARCH]
	if !ok {
		return domain.Image{}, fmt.Errorf("no %s image", kind)
	}
	path := fmt.Sprintf("image-debian13-%s/cago-debian13-%s-%s-%s.qcow2", release, kind, d.GOARCH, release)
	return domain.Image{
		Location: "https://github.com/kakala666/Cago/releases/download/" + path,
		Path:     path,
		Arch:     arch,
		Digest:   "sha512:" + digest,
		Kind:     kind,
	}, nil
}
