// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package lima is the runtime adapter backed by Lima. It is one of only two
// packages allowed to import Lima (see docs/ARCHITECTURE.md §2).
package lima

import limaversion "github.com/lima-vm/lima/v2/pkg/version"

// EngineVersion reports the version of the vendored Lima engine.
func EngineVersion() string {
	return limaversion.Version
}
