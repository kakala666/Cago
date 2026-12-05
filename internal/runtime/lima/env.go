// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import "path/filepath"

// Env is the environment Lima must see, set before any Lima code runs: its
// instances (LIMA_HOME) and its download cache (LIMA_CACHE_HOME) both live in
// Cago's data directory, apart from any Lima the user installed.
func Env(dataDir string) map[string]string {
	return map[string]string{
		"LIMA_HOME":       filepath.Join(dataDir, "lima"),
		"LIMA_CACHE_HOME": filepath.Join(dataDir, "images"),
	}
}
