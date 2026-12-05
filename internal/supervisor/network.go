// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/lima-vm/lima/v2/pkg/driver/qemu"
	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limayaml"
	"github.com/sirupsen/logrus"

	"github.com/kakala666/cago/internal/egress"
)

// netSocket is the network stack's socket in the instance directory; QEMU's
// network card connects to it.
const netSocket = "net.sock"

// machineNetwork is the Machine's network (ADR-0003), served for as long as
// the supervisor runs.
type machineNetwork struct {
	net *egress.Network
	ln  net.Listener
}

// startNetwork starts the Machine's network and tells the QEMU driver, which
// runs in this process, to connect the network card to it. It must run
// before the host agent starts QEMU.
func startNetwork(ctx context.Context, inst *limatype.Instance) (*machineNetwork, error) {
	n, err := egress.New(egress.Config{
		Dialer:   &net.Dialer{}, // Direct
		GuestMAC: limayaml.MACAddress(inst.Dir),
	})
	if err != nil {
		return nil, err
	}
	sock := filepath.Join(inst.Dir, netSocket)
	if err := os.RemoveAll(sock); err != nil {
		n.Close()
		return nil, err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "unix", sock)
	if err != nil {
		n.Close()
		return nil, fmt.Errorf("network socket: %w", err)
	}
	if err := os.Setenv(qemu.CagoNetstackSocketEnv, sock); err != nil {
		ln.Close()
		n.Close()
		return nil, err
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				if !errors.Is(err, net.ErrClosed) {
					logrus.WithError(err).Error("network socket stopped accepting")
				}
				return
			}
			go func() {
				defer conn.Close()
				if err := n.AcceptQEMU(ctx, conn); err != nil && ctx.Err() == nil {
					logrus.WithError(err).Warn("QEMU network connection ended")
				}
			}()
		}
	}()
	return &machineNetwork{net: n, ln: ln}, nil
}

// exposeSSH forwards the host's SSH port of the Machine to its sshd, which
// QEMU's slirp did before.
func (m *machineNetwork) exposeSSH(sshAddress string, sshLocalPort int) error {
	_, err := m.net.Expose(net.JoinHostPort(sshAddress, fmt.Sprint(sshLocalPort)), 22)
	return err
}

func (m *machineNetwork) Close() {
	m.ln.Close()
	m.net.Close()
}
