// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// (Cago) Cago ships its own virtiofsd, so that virtiofs Mounts need nothing
// installed on the host.

package qemu

import (
	"fmt"
	"os"
)

// CagoVirtiofsdEnv names the virtiofsd to use, ahead of any the host has.
const CagoVirtiofsdEnv = "CAGO_VIRTIOFSD"

// cagoVirtiofsd returns the virtiofsd CagoVirtiofsdEnv names, if any.
func cagoVirtiofsd() (path string, set bool, err error) {
	path = os.Getenv(CagoVirtiofsdEnv)
	if path == "" {
		return "", false, nil
	}
	if _, err = os.Stat(path); err != nil {
		return "", true, fmt.Errorf("%s: %w", CagoVirtiofsdEnv, err)
	}
	return path, true, nil
}
