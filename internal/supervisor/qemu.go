// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package supervisor

import (
	"context"
	"net"
	"os"

	"github.com/lima-vm/lima/v2/pkg/driver/qemu"
)

// qemuHooks hooks Cago into Lima's QEMU driver through Cago's changes to it
// (docs/ARCHITECTURE.md §4). It is the only place in the supervisor that uses
// them. Importing the driver also registers it with Lima: it runs Machines on
// Windows (WHPX) and Linux (KVM).
type qemuHooks struct{}

func (qemuHooks) UseNetworkSocket(path string) error {
	return os.Setenv(qemu.CagoNetstackSocketEnv, path)
}

func (qemuHooks) SetGuestAgentDialer(dial func(context.Context) (net.Conn, error)) {
	qemu.SetCagoGuestAgentDialer(dial)
}

func (qemuHooks) UseVirtiofsd(path string) error {
	return os.Setenv(qemu.CagoVirtiofsdEnv, path)
}
