// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package supervisor

import (
	"os"
	"path/filepath"
)

// useOwnVirtiofsd makes the driver's virtiofs Mounts use the virtiofsd that
// comes with Cago, in dir (next to cago-supervisor), so that the host needs
// none installed.
func useOwnVirtiofsd(dir string, driver DriverHooks) error {
	own := filepath.Join(dir, "virtiofsd")
	if _, err := os.Stat(own); err != nil {
		return nil //nolint:nilerr // none bundled (e.g. a development build): the host's, if any
	}
	return driver.UseVirtiofsd(own)
}
