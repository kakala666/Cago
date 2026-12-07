// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/kakala666/cago/internal/domain"
)

// probeTimeout bounds each program a Host Check runs.
const probeTimeout = 10 * time.Second

// hostChecks runs Linux's Host Checks; virtiofsd's only if cagod gave its
// probe (Host.WithVirtiofsdProbe).
func hostChecks(ctx context.Context, virtiofsd func(context.Context) error) []domain.HostCheck {
	checks := []domain.HostCheck{
		CheckQEMU(ctx, runtime.GOARCH, versionOutput),
		CheckKVM(runtime.GOARCH, openKVM),
	}
	if virtiofsd != nil {
		checks = append(checks, CheckVirtiofsd(ctx, appArmorRestrictsUserns(), virtiofsd))
	}
	return append(checks, CheckSecretService(ctx, secretServiceAvailable), CheckPing(pingGroupRange, userGroups()))
}

// pingGroupRange reads net.ipv4.ping_group_range.
func pingGroupRange() (string, error) {
	b, err := os.ReadFile("/proc/sys/net/ipv4/ping_group_range")
	return string(b), err
}

// userGroups are the groups the kernel checks ping_group_range against: the
// effective group and the supplementary ones.
func userGroups() []int {
	groups, _ := os.Getgroups()
	return append(groups, os.Getegid())
}

// secretServiceName is the Secret Service's well-known name on D-Bus.
const secretServiceName = "org.freedesktop.secrets"

// secretServiceAvailable reports whether a Secret Service runs on the
// session bus, or D-Bus can start one on demand. It does not touch any
// collection, which could ask the user to unlock it.
func secretServiceAvailable(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return false, err
	}
	defer conn.Close()
	bus := conn.BusObject()
	var owned bool
	if err := bus.CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, secretServiceName).Store(&owned); err != nil {
		return false, err
	}
	if owned {
		return true, nil
	}
	var activatable []string
	if err := bus.CallWithContext(ctx, "org.freedesktop.DBus.ListActivatableNames", 0).Store(&activatable); err != nil {
		return false, err
	}
	return slices.Contains(activatable, secretServiceName), nil
}

// appArmorRestrictsUserns reports that AppArmor keeps unprivileged programs
// from creating user namespaces (Ubuntu 23.10 and later).
func appArmorRestrictsUserns() bool {
	b, err := os.ReadFile("/proc/sys/kernel/apparmor_restrict_unprivileged_userns")
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

// versionOutput runs `binary --version` from PATH and returns its output.
func versionOutput(ctx context.Context, binary string) (string, error) {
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
