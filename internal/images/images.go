// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package images provides the image Machines boot from.
package images

import (
	"context"
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

// Debian13 serves Debian's official Debian 13 genericcloud images, pinned
// with their digests (from Lima's debian-13 template). It stands in until
// Cago's own golden image (ADR-0006) is built and published.
type Debian13 struct {
	GOARCH string // the host architecture, e.g. runtime.GOARCH
}

// Image returns the pinned image for the host architecture. Until Cago's own
// images are published, Debian's stands in for both kinds, as a Minimal Image:
// it holds none of the Tools, which Machines then download at first boot.
func (d Debian13) Image(context.Context, domain.ImageKind) (domain.Image, error) {
	switch d.GOARCH {
	case "amd64":
		return domain.Image{
			Location: "https://cloud.debian.org/images/cloud/trixie/20261130-2678/debian-13-genericcloud-amd64-20261130-2678.qcow2",
			Arch:     "x86_64",
			Digest:   "sha512:f5bb8e84eb2b99de53f38b2cfaad68364bdcebace3007235c367678f03b628d18b09fc20ee214c25c85a6f3e6eb4cdb68fce9978337e8939ca1f35d76ecf8407",
			Kind:     domain.MinimalImage,
		}, nil
	case "arm64":
		return domain.Image{
			Location: "https://cloud.debian.org/images/cloud/trixie/20261130-2678/debian-13-genericcloud-arm64-20261130-2678.qcow2",
			Arch:     "aarch64",
			Digest:   "sha512:8254d49dc756d25f7b0f4cf867eeef535882603734e8db258670da42e29cc58dc0c0b72792ae4be26a64aa75d9be80c608cba7e5928822f36394ea2b5ae7a050",
			Kind:     domain.MinimalImage,
		}, nil
	default:
		return domain.Image{}, fmt.Errorf("no image for host architecture %s", d.GOARCH)
	}
}
