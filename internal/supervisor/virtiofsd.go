// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package supervisor

import (
	"os"
	"path/filepath"

	"github.com/lima-vm/lima/v2/pkg/driver/qemu"
)

// useOwnVirtiofsd makes QEMU's virtiofs Mounts use the virtiofsd that comes
// with Cago, next to cago-supervisor, so that the host needs none installed.
func useOwnVirtiofsd() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	own := filepath.Join(filepath.Dir(exe), "virtiofsd")
	if _, err := os.Stat(own); err != nil {
		return nil //nolint:nilerr // none bundled (e.g. a development build): the host's, if any
	}
	return os.Setenv(qemu.CagoVirtiofsdEnv, own)
}
