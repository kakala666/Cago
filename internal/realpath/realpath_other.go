// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package realpath

import "path/filepath"

func resolve(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
