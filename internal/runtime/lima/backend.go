// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"log/slog"
)

// HostInfo is what the backend depends on: the host's operating system and
// architecture, as Go names them (runtime.GOOS, runtime.GOARCH).
type HostInfo struct {
	OS   string
	Arch string
}

// Backend is how Machines run on this host: Lima's VM type, how Mounts are
// shared, and whether Lima must use the QEMU that comes with Cago.
type Backend struct {
	VMType    string // "qemu" or "vz"
	MountType string // "reverse-sshfs" or "virtiofs"
	// CagosQEMU puts the QEMU that comes with Cago first on PATH (Windows:
	// a build with fixes Cago needs, ARCHITECTURE §4). Elsewhere, the host's.
	CagosQEMU bool
}

// SelectBackend decides the backend for host. probeVirtiofsd reports whether
// Cago's virtiofsd can run here with its sandbox (ProbeVirtiofsd); it is
// asked only where virtiofsd would be used.
//
//   - Windows: QEMU, Cago's own build; Mounts over SSHFS, as QEMU on Windows
//     has no virtiofs (the Workspace is synchronized instead, ADR-0013).
//   - Linux: QEMU, the host's; Mounts over virtiofs (the Debian cloud kernel
//     has no 9p) if virtiofsd's sandbox can run, else over SSHFS, slower.
func SelectBackend(ctx context.Context, host HostInfo, probeVirtiofsd func(context.Context) error) (Backend, error) {
	if host.OS == "windows" {
		return Backend{VMType: "qemu", MountType: "reverse-sshfs", CagosQEMU: true}, nil
	}
	if err := probeVirtiofsd(ctx); err != nil {
		slog.Warn("sharing Mounts over SSHFS, which is slower than virtiofs", "reason", err.Error(),
			"fix", "sudo cago setup")
		return Backend{VMType: "qemu", MountType: "reverse-sshfs"}, nil
	}
	return Backend{VMType: "qemu", MountType: "virtiofs"}, nil
}
