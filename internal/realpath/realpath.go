// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package realpath finds where a path leads through the links and junctions
// on the way: cagod, before it moves the storage, and the UI, before it
// asks to, check the folder with it.
//
// It uses only the standard library and golang.org/x/sys, so that every
// layer may depend on it.
package realpath

// Resolve returns the path that path leads to through the symbolic links
// and, on Windows, the junctions on the way, which filepath.EvalSymlinks
// no longer follows there (Go 1.23, GODEBUG winsymlink). path must exist.
func Resolve(path string) (string, error) {
	return resolve(path)
}
