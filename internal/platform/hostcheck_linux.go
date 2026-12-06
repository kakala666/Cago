// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/kakala666/cago/internal/domain"
)

// probeTimeout bounds each program a Host Check runs.
const probeTimeout = 10 * time.Second

func hostChecks(ctx context.Context) []domain.HostCheck {
	return []domain.HostCheck{
		CheckQEMU(ctx, runtime.GOARCH, commandOutput),
		CheckKVM(runtime.GOARCH, openKVM),
	}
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
