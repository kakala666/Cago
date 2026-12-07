// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/kakala666/cago/internal/domain"
)

// QEMUVersion is a QEMU release, e.g. 8.2.2.
type QEMUVersion struct {
	Major, Minor, Patch int
}

func (v QEMUVersion) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// Compare returns -1, 0 or +1 as v is older than, the same as, or newer than w.
func (v QEMUVersion) Compare(w QEMUVersion) int {
	return cmp.Or(cmp.Compare(v.Major, w.Major), cmp.Compare(v.Minor, w.Minor), cmp.Compare(v.Patch, w.Patch))
}

// minimumQEMU is the oldest QEMU Cago runs on: Cago's network needs
// `-netdev stream` (ARCHITECTURE §8), new in QEMU 7.2.
var minimumQEMU = QEMUVersion{7, 2, 0}

var qemuVersionLine = regexp.MustCompile(`^QEMU emulator version (\d+)\.(\d+)\.(\d+)`)

// ParseQEMUVersion reads the version from the output of
// `qemu-system-<arch> --version`.
func ParseQEMUVersion(output string) (QEMUVersion, bool) {
	m := qemuVersionLine.FindStringSubmatch(output)
	if m == nil {
		return QEMUVersion{}, false
	}
	var parts [3]int
	for i := range parts {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return QEMUVersion{}, false
		}
		parts[i] = n
	}
	return QEMUVersion{parts[0], parts[1], parts[2]}, true
}

// CheckQEMU checks the host's QEMU for goarch (Linux, where Cago uses the
// host's QEMU). versionOf runs `<binary> --version` and returns its output,
// or an error if the binary cannot be run (e.g. it is not installed).
func CheckQEMU(ctx context.Context, goarch string, versionOf func(ctx context.Context, binary string) (string, error)) domain.HostCheck {
	binary := "qemu-system-" + ArchName(goarch)
	withInstallFix := func(status domain.HostCheckStatus, reason domain.HostCheckReason, details map[string]string) domain.HostCheck {
		return domain.HostCheck{Name: "qemu", Status: status, Reason: reason, Details: details, Fix: installQEMU(goarch)}
	}
	output, err := versionOf(ctx, binary)
	if err != nil {
		return withInstallFix(domain.HostCheckFailed, domain.QEMUMissing, map[string]string{"binary": binary})
	}
	v, ok := ParseQEMUVersion(output)
	if !ok {
		return withInstallFix(domain.HostCheckWarning, domain.QEMUUnknownVersion,
			map[string]string{"binary": binary, "minimum": minimumQEMU.String()})
	}
	if v.Compare(minimumQEMU) < 0 {
		return withInstallFix(domain.HostCheckFailed, domain.QEMUTooOld,
			map[string]string{"binary": binary, "version": v.String(), "minimum": minimumQEMU.String()})
	}
	return domain.HostCheck{
		Name: "qemu", Status: domain.HostCheckPassed, Reason: domain.QEMUOK,
		Details: map[string]string{"binary": binary, "version": v.String()},
	}
}

// CheckKVM checks that the current user can use KVM, which QEMU accelerates
// Machines with on Linux. openKVM opens /dev/kvm for reading and writing, as
// QEMU does, and closes it.
func CheckKVM(goarch string, openKVM func() error) domain.HostCheck {
	check := domain.HostCheck{Name: "kvm", Status: domain.HostCheckFailed}
	switch err := openKVM(); {
	case err == nil:
		check.Status, check.Reason = domain.HostCheckPassed, domain.KVMOK
	case errors.Is(err, fs.ErrPermission):
		// Access goes with the kvm group, which applies from the next login.
		check.Reason = domain.KVMNoAccess
		check.Fix = []domain.HostFix{{Label: "Linux", Command: "sudo usermod -aG kvm $USER"}}
	case errors.Is(err, fs.ErrNotExist):
		// Virtualization is off in the firmware, or KVM's module is not
		// loaded; arm64 kernels have it built in.
		check.Reason = domain.KVMMissing
		if goarch == "amd64" {
			check.Fix = []domain.HostFix{
				{Label: "Intel", Command: "sudo modprobe kvm_intel"},
				{Label: "AMD", Command: "sudo modprobe kvm_amd"},
			}
		}
	default:
		check.Reason = domain.KVMError
		check.Details = map[string]string{"error": err.Error()}
	}
	return check
}

// CheckVirtiofsd checks that Cago's virtiofsd can run its sandbox, which
// Mounts are shared over virtiofs with; without it they are shared over
// SSHFS, slower, so this is a warning at most. probe runs virtiofsd
// (runtime/lima's ProbeVirtiofsd). restrictsUserns reports that AppArmor
// keeps unprivileged programs from creating the user namespace the sandbox
// needs (Ubuntu 23.10 and later), which `sudo cago setup` lifts for Cago's
// virtiofsd alone.
func CheckVirtiofsd(ctx context.Context, restrictsUserns bool, probe func(context.Context) error) domain.HostCheck {
	err := probe(ctx)
	if err == nil {
		return domain.HostCheck{Name: "virtiofsd", Status: domain.HostCheckPassed, Reason: domain.VirtiofsdOK}
	}
	check := domain.HostCheck{
		Name: "virtiofsd", Status: domain.HostCheckWarning, Reason: domain.VirtiofsdSandbox,
		Details: map[string]string{"error": err.Error()},
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		check.Reason = domain.VirtiofsdMissing
	case restrictsUserns:
		check.Reason = domain.VirtiofsdAppArmor
		check.Fix = []domain.HostFix{{Label: "AppArmor", Command: "sudo cago setup"}}
	}
	return check
}

// CheckSecretService checks that Linux's Secret Service is there to keep
// Secrets in. Cago never falls back to plain files (ADR-0007), so without it
// this fails. available reports whether a Secret Service runs on the D-Bus
// session bus or can be started on it; an error if the bus cannot be reached.
func CheckSecretService(ctx context.Context, available func(context.Context) (bool, error)) domain.HostCheck {
	check := domain.HostCheck{Name: "secret-service", Status: domain.HostCheckFailed}
	switch ok, err := available(ctx); {
	case err != nil:
		check.Reason = domain.SecretServiceNoSessionBus
		check.Details = map[string]string{"error": err.Error()}
	case !ok:
		check.Reason = domain.SecretServiceMissing
		check.Fix = []domain.HostFix{
			{Label: "Debian, Ubuntu", Command: "sudo apt install gnome-keyring"},
			{Label: "Fedora", Command: "sudo dnf install gnome-keyring"},
			{Label: "Arch Linux", Command: "sudo pacman -S gnome-keyring"},
			{Label: "openSUSE", Command: "sudo zypper install gnome-keyring"},
		}
	default:
		check.Status, check.Reason = domain.HostCheckPassed, domain.SecretServiceOK
	}
	return check
}

// CheckPing checks that Machines' pings can be sent from the host without
// privileges (Linux's ICMP datagram sockets): net.ipv4.ping_group_range must
// take in one of the user's groups (systemd's default takes in all; the
// kernel's, none). Without it pings from Machines go unanswered, nothing
// else, so this is a warning at most. groupRange reads the setting; groups
// are the user's group IDs.
func CheckPing(groupRange func() (string, error), groups []int) domain.HostCheck {
	check := domain.HostCheck{Name: "ping", Status: domain.HostCheckWarning, Reason: domain.PingUnknown}
	s, err := groupRange()
	if err != nil {
		check.Details = map[string]string{"error": err.Error()}
		return check
	}
	fields := strings.Fields(s)
	var low, high int
	if len(fields) == 2 {
		low, err = strconv.Atoi(fields[0])
		if err == nil {
			high, err = strconv.Atoi(fields[1])
		}
	}
	if len(fields) != 2 || err != nil {
		check.Details = map[string]string{"error": fmt.Sprintf("cannot read net.ipv4.ping_group_range %q", strings.TrimSpace(s))}
		return check
	}
	for _, g := range groups {
		if low <= g && g <= high {
			return domain.HostCheck{Name: "ping", Status: domain.HostCheckPassed, Reason: domain.PingOK}
		}
	}
	check.Reason = domain.PingNotPermitted
	check.Details = map[string]string{"range": strings.Join(fields, " ")}
	check.Fix = []domain.HostFix{{
		Label:   "Linux",
		Command: "echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/90-cago-ping.conf && sudo sysctl --system",
	}}
	return check
}

// installQEMU installs QEMU, qemu-img and the UEFI firmware Lima boots with,
// on common distributions.
func installQEMU(goarch string) []domain.HostFix {
	if goarch == "arm64" {
		return []domain.HostFix{
			{Label: "Debian, Ubuntu", Command: "sudo apt install qemu-system-arm qemu-utils qemu-efi-aarch64"},
			{Label: "Fedora", Command: "sudo dnf install qemu-kvm"},
			{Label: "Arch Linux", Command: "sudo pacman -S qemu-system-aarch64 qemu-img edk2-aarch64"},
			{Label: "openSUSE", Command: "sudo zypper install qemu-arm qemu-tools qemu-uefi-aarch64"},
		}
	}
	return []domain.HostFix{
		{Label: "Debian, Ubuntu", Command: "sudo apt install qemu-system-x86 qemu-utils ovmf"},
		{Label: "Fedora", Command: "sudo dnf install qemu-kvm"},
		{Label: "Arch Linux", Command: "sudo pacman -S qemu-base edk2-ovmf"},
		{Label: "openSUSE", Command: "sudo zypper install qemu-x86 qemu-tools qemu-ovmf-x86_64"},
	}
}
