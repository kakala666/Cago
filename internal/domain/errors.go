// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"errors"
	"strings"
)

// ErrNotFound reports a missing Machine, Identity, Template or other entry.
var ErrNotFound = errors.New("not found")

// ErrExists reports an attempt to create something that already exists.
var ErrExists = errors.New("already exists")

// LoadProblem is an entry that could not be loaded while listing; the rest of
// the list is still usable.
type LoadProblem struct {
	Name string
	Err  error
}

// Image is the disk image a Machine boots from (see GLOSSARY.md).
type Image struct {
	Location string // URL or local path
	// Path is where the image lies within a release, which mirrors serve
	// under their own base URL; empty for an image outside a release.
	Path string
	// Mirrors are other places to download it from, tried before Location.
	Mirrors []string
	Arch    string // e.g. "x86_64", "aarch64"
	Digest  string // e.g. "sha256:..."
	// Kind is what the image really is, which tells which Tools it holds.
	Kind ImageKind
}

// WithMirrors returns the image to download from the mirrors' base URLs
// first. Whatever a mirror serves must still match the digest.
func (i Image) WithMirrors(bases []string) Image {
	i.Mirrors = nil
	if i.Path == "" {
		return i
	}
	for _, base := range bases {
		i.Mirrors = append(i.Mirrors, strings.TrimSuffix(base, "/")+"/"+i.Path)
	}
	return i
}
