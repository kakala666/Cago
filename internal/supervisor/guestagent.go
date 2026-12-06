// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package supervisor

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/lima-vm/lima/v2/pkg/driver/qemu"
	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limatype/dirnames"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"golang.org/x/crypto/ssh"

	"github.com/kakala666/cago/internal/guestagent"
)

// reachGuestAgent makes the QEMU driver reach the guest agent over SSH
// through the Machine's network stack (issue #1), instead of virtio-serial.
// It must run before the host agent is created, which configures the guest
// agent's channel. The returned function undoes it.
func (m *machineNetwork) reachGuestAgent(inst *limatype.Instance) (func(), error) {
	configDir, err := dirnames.LimaConfigDir()
	if err != nil {
		return nil, err
	}
	keyFile := filepath.Join(configDir, filenames.UserPrivateKey)
	pem, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("the machine's ssh key: %w", err)
	}
	key, err := ssh.ParsePrivateKey(pem)
	if err != nil {
		return nil, fmt.Errorf("the machine's ssh key %s: %w", keyFile, err)
	}
	dialer := guestagent.NewDialer(func(ctx context.Context) (net.Conn, error) {
		return m.net.DialGuest(ctx, 22)
	}, *inst.Config.User.Name, key)
	qemu.SetCagoGuestAgentDialer(dialer.DialContext)
	return func() {
		qemu.SetCagoGuestAgentDialer(nil)
		dialer.Close()
	}, nil
}
