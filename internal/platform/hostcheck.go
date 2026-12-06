// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strconv"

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
// `-netdev stream` (ARCHITECTURE §7), new in QEMU 7.2.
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
	binary := "qemu-system-" + qemuArch(goarch)
	fail := func(status domain.HostCheckStatus, reason string, details map[string]string) domain.HostCheck {
		return domain.HostCheck{Name: "qemu", Status: status, Reason: reason, Details: details, Fix: installQEMU(goarch)}
	}
	output, err := versionOf(ctx, binary)
	if err != nil {
		return fail(domain.HostCheckFailed, "qemu/missing", map[string]string{"binary": binary})
	}
	v, ok := ParseQEMUVersion(output)
	if !ok {
		return fail(domain.HostCheckWarning, "qemu/unknown-version",
			map[string]string{"binary": binary, "minimum": minimumQEMU.String()})
	}
	if v.Compare(minimumQEMU) < 0 {
		return fail(domain.HostCheckFailed, "qemu/too-old",
			map[string]string{"binary": binary, "version": v.String(), "minimum": minimumQEMU.String()})
	}
	return domain.HostCheck{
		Name: "qemu", Status: domain.HostCheckPassed, Reason: "qemu/ok",
		Details: map[string]string{"binary": binary, "version": v.String()},
	}
}

// qemuArch is QEMU's name for a Go architecture.
func qemuArch(goarch string) string {
	if goarch == "arm64" {
		return "aarch64"
	}
	return "x86_64"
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
