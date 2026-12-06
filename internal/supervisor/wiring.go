// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package supervisor

import (
	"context"
	"net"

	"github.com/lima-vm/lima/v2/pkg/limatype"
)

// DriverHooks is how the supervisor hooks Cago into the VM driver that runs
// in its process (docs/ARCHITECTURE.md §4). Only QEMU implements it today.
type DriverHooks interface {
	// UseNetworkSocket connects the Machine's network card to the network
	// stack served on the Unix socket path.
	UseNetworkSocket(path string) error
	// SetGuestAgentDialer makes the driver reach the guest agent with dial;
	// nil restores the driver's own way.
	SetGuestAgentDialer(dial func(context.Context) (net.Conn, error))
	// UseVirtiofsd makes the driver's virtiofs Mounts use the virtiofsd at
	// path, ahead of any the host has.
	UseVirtiofsd(path string) error
}

// Setup is what Start wires up for a Machine.
type Setup struct {
	Instance *limatype.Instance
	Driver   DriverHooks
	// SSHKeyFile is Lima's private key, which the guest agent channel logs
	// in with.
	SSHKeyFile string
	// VirtiofsdDir is where the virtiofsd that comes with Cago would be.
	VirtiofsdDir string
}

// Wiring is a Machine's network stack and guest agent channel, hooked into
// its VM driver.
type Wiring struct {
	network *machineNetwork
	unreach func()
}

// Start serves the Machine's network stack and hooks it, the guest agent
// channel over it, and the bundled virtiofsd, if any, into the driver. It
// must run before the host agent is created, which starts the VM. Stop
// undoes it.
func Start(ctx context.Context, s Setup) (*Wiring, error) {
	if err := useOwnVirtiofsd(s.VirtiofsdDir, s.Driver); err != nil {
		return nil, err
	}
	network, err := startNetwork(ctx, s.Instance, s.Driver)
	if err != nil {
		return nil, err
	}
	unreach, err := network.reachGuestAgent(s.Instance, s.SSHKeyFile, s.Driver)
	if err != nil {
		network.Close()
		return nil, err
	}
	return &Wiring{network: network, unreach: unreach}, nil
}

// ExposeSSH forwards the host's SSH port of the Machine to its sshd.
func (w *Wiring) ExposeSSH(sshAddress string, sshLocalPort int) error {
	return w.network.exposeSSH(sshAddress, sshLocalPort)
}

// Stop unhooks the driver and closes the network stack.
func (w *Wiring) Stop() {
	w.unreach()
	w.network.Close()
}
