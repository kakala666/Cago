// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package secrets

import dbus "github.com/godbus/dbus/v5"

// reachSessionBus connects to the D-Bus session bus, where the Secret Service
// runs. The connection is shared, and go-keyring goes on to use it.
func reachSessionBus() error {
	if _, err := dbus.SessionBus(); err != nil {
		return &noSessionBusError{err: err}
	}
	return nil
}
