// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/kakala666/cago/internal/domain"
)

// probeTimeout bounds each program a Host Check runs.
const probeTimeout = 10 * time.Second

// hostChecks runs Linux's Host Checks; virtiofsd's only if cagod gave its
// probe (Host.WithVirtiofsdProbe).
func hostChecks(ctx context.Context, virtiofsd func(context.Context) error) []domain.HostCheck {
	checks := []domain.HostCheck{
		CheckQEMU(ctx, runtime.GOARCH, commandOutput),
		CheckKVM(runtime.GOARCH, openKVM),
	}
	if virtiofsd != nil {
		checks = append(checks, CheckVirtiofsd(ctx, appArmorRestrictsUserns(), virtiofsd))
	}
	return checks
}

// appArmorRestrictsUserns reports that AppArmor keeps unprivileged programs
// from creating user namespaces (Ubuntu 23.10 and later).
func appArmorRestrictsUserns() bool {
	b, err := os.ReadFile("/proc/sys/kernel/apparmor_restrict_unprivileged_userns")
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

// commandOutput runs `binary --version` from PATH and returns its output.
func commandOutput(ctx context.Context, binary string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, binary, "--version").Output() //nolint:gosec // a fixed QEMU binary name
	return string(out), err
}

// openKVM opens /dev/kvm as QEMU does.
func openKVM() error {
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return f.Close()
}
