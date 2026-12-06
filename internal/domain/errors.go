// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import "errors"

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
	Arch     string // e.g. "x86_64", "aarch64"
	Digest   string // e.g. "sha256:..."
	// Kind is what the image really is, which tells which Tools it holds:
	// until the Golden Image is published, it stands in as a Minimal Image.
	Kind ImageKind
}
