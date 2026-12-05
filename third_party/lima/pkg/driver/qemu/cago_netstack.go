// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package qemu

import (
	"fmt"

	"github.com/lima-vm/lima/v2/pkg/networks"
)

// CagoNetstackSocketEnv (Cago) names the Unix socket of Cago's network stack
// (internal/egress), which cago-supervisor sets before the driver starts QEMU.
// The network card then connects to it, and the network stack, not slirp,
// forwards the SSH port.
const CagoNetstackSocketEnv = "CAGO_NETSTACK_SOCKET"

// defaultNetdev is the -netdev of the default network card: Cago's network
// stack when cagoSocket is set, otherwise QEMU's slirp with the SSH port
// forwarded.
func defaultNetdev(sshAddress string, sshLocalPort int, cagoSocket string) string {
	if cagoSocket != "" {
		return "stream,id=net0,server=off,addr.type=unix,addr.path=" + cagoSocket
	}
	return fmt.Sprintf("user,id=net0,net=%s,dhcpstart=%s,hostfwd=tcp:%s:%d-:22",
		networks.SlirpNetwork, networks.SlirpIPAddress, sshAddress, sshLocalPort)
}
