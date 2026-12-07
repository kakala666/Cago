// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/platform"
)

func TestParseQEMUVersion(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"QEMU emulator version 8.2.2 (Debian 1:8.2.2+ds-0ubuntu1.4)\nCopyright (c) 2003-2023 Fabrice Bellard\n": "8.2.2",
		"QEMU emulator version 10.0.0\n":   "10.0.0",
		"QEMU emulator version 7.2.15\r\n": "7.2.15",
		"QEMU emulator version 9.1\n":      "",
		"qemu-system-x86_64: not found\n":  "",
		"":                                 "",
	}
	for output, want := range tests {
		v, ok := platform.ParseQEMUVersion(output)
		if want == "" {
			assert.Assert(t, !ok, output)
			continue
		}
		assert.Assert(t, ok, output)
		assert.Equal(t, v.String(), want, output)
	}
}

// qemuAnswers is a QEMU probe that knows only the QEMU it was given.
func qemuAnswers(binary, output string) func(context.Context, string) (string, error) {
	return func(_ context.Context, name string) (string, error) {
		if name != binary {
			return "", errors.New("executable file not found in $PATH")
		}
		return output, nil
	}
}

func TestCheckQEMU(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		arch        string
		probe       func(context.Context, string) (string, error)
		wantStatus  domain.HostCheckStatus
		wantReason  domain.HostCheckReason
		wantDetails map[string]string
	}{
		{
			name:        "recent enough",
			arch:        "amd64",
			probe:       qemuAnswers("qemu-system-x86_64", "QEMU emulator version 8.2.2 (Debian 1:8.2.2+ds-0ubuntu1.4)\n"),
			wantStatus:  domain.HostCheckPassed,
			wantReason:  "qemu/ok",
			wantDetails: map[string]string{"binary": "qemu-system-x86_64", "version": "8.2.2"},
		},
		{
			name:        "exactly the minimum, arm64",
			arch:        "arm64",
			probe:       qemuAnswers("qemu-system-aarch64", "QEMU emulator version 7.2.0\n"),
			wantStatus:  domain.HostCheckPassed,
			wantReason:  "qemu/ok",
			wantDetails: map[string]string{"binary": "qemu-system-aarch64", "version": "7.2.0"},
		},
		{
			name:        "missing",
			arch:        "amd64",
			probe:       qemuAnswers("qemu-system-aarch64", "QEMU emulator version 9.0.0\n"),
			wantStatus:  domain.HostCheckFailed,
			wantReason:  "qemu/missing",
			wantDetails: map[string]string{"binary": "qemu-system-x86_64"},
		},
		{
			// Ubuntu 22.04's QEMU has no -netdev stream, which Cago's network uses.
			name:        "too old",
			arch:        "amd64",
			probe:       qemuAnswers("qemu-system-x86_64", "QEMU emulator version 6.2.0 (Debian 1:6.2+dfsg-2ubuntu6.22)\n"),
			wantStatus:  domain.HostCheckFailed,
			wantReason:  "qemu/too-old",
			wantDetails: map[string]string{"binary": "qemu-system-x86_64", "version": "6.2.0", "minimum": "7.2.0"},
		},
		{
			name:        "version unknown",
			arch:        "amd64",
			probe:       qemuAnswers("qemu-system-x86_64", "something else\n"),
			wantStatus:  domain.HostCheckWarning,
			wantReason:  "qemu/unknown-version",
			wantDetails: map[string]string{"binary": "qemu-system-x86_64", "minimum": "7.2.0"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := platform.CheckQEMU(t.Context(), tt.arch, tt.probe)
			assert.Equal(t, c.Name, "qemu")
			assert.Equal(t, c.Status, tt.wantStatus)
			assert.Equal(t, c.Reason, tt.wantReason)
			assert.DeepEqual(t, c.Details, tt.wantDetails)
			if tt.wantStatus == domain.HostCheckPassed {
				assert.Equal(t, len(c.Fix), 0, "nothing to fix")
			}
		})
	}
}

func TestCheckKVM(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		arch        string
		open        error // what opening /dev/kvm gives
		wantStatus  domain.HostCheckStatus
		wantReason  domain.HostCheckReason
		wantDetails map[string]string
		wantFix     []domain.HostFix
	}{
		{
			name:       "usable",
			arch:       "amd64",
			wantStatus: domain.HostCheckPassed,
			wantReason: "kvm/ok",
		},
		{
			// The user is not in the kvm group, or joined it without logging in again.
			name:       "no access",
			arch:       "amd64",
			open:       &fs.PathError{Op: "open", Path: "/dev/kvm", Err: fs.ErrPermission},
			wantStatus: domain.HostCheckFailed,
			wantReason: "kvm/no-access",
			wantFix:    []domain.HostFix{{Label: "Linux", Command: "sudo usermod -aG kvm $USER"}},
		},
		{
			// Virtualization is off in the firmware, or KVM's module is not loaded.
			name:       "missing",
			arch:       "amd64",
			open:       &fs.PathError{Op: "open", Path: "/dev/kvm", Err: fs.ErrNotExist},
			wantStatus: domain.HostCheckFailed,
			wantReason: "kvm/missing",
			wantFix: []domain.HostFix{
				{Label: "Intel", Command: "sudo modprobe kvm_intel"},
				{Label: "AMD", Command: "sudo modprobe kvm_amd"},
			},
		},
		{
			// arm64 kernels have KVM built in: there is no module to load.
			name:       "missing, arm64",
			arch:       "arm64",
			open:       &fs.PathError{Op: "open", Path: "/dev/kvm", Err: fs.ErrNotExist},
			wantStatus: domain.HostCheckFailed,
			wantReason: "kvm/missing",
		},
		{
			name:        "other error",
			arch:        "amd64",
			open:        errors.New("open /dev/kvm: device or resource busy"),
			wantStatus:  domain.HostCheckFailed,
			wantReason:  "kvm/error",
			wantDetails: map[string]string{"error": "open /dev/kvm: device or resource busy"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := platform.CheckKVM(tt.arch, func() error { return tt.open })
			assert.Equal(t, c.Name, "kvm")
			assert.Equal(t, c.Status, tt.wantStatus)
			assert.Equal(t, c.Reason, tt.wantReason)
			assert.DeepEqual(t, c.Details, tt.wantDetails)
			assert.DeepEqual(t, c.Fix, tt.wantFix)
		})
	}
}

func TestCheckVirtiofsd(t *testing.T) {
	t.Parallel()
	const denied = "virtiofsd cannot run here: Error entering sandbox: Failed to create user namespace: Permission denied"
	setup := []domain.HostFix{{Label: "AppArmor", Command: "sudo cago setup"}}
	tests := []struct {
		name string
		// restricts: AppArmor keeps unprivileged programs from creating
		// user namespaces (Ubuntu 23.10 and later).
		restricts   bool
		probe       error
		wantStatus  domain.HostCheckStatus
		wantReason  domain.HostCheckReason
		wantDetails map[string]string
		wantFix     []domain.HostFix
	}{
		{
			name:       "sandbox runs",
			wantStatus: domain.HostCheckPassed,
			wantReason: "virtiofsd/ok",
		},
		{
			name:       "sandbox runs: the profile is installed",
			restricts:  true,
			wantStatus: domain.HostCheckPassed,
			wantReason: "virtiofsd/ok",
		},
		{
			name:        "AppArmor forbids the sandbox",
			restricts:   true,
			probe:       errors.New(denied),
			wantStatus:  domain.HostCheckWarning,
			wantReason:  "virtiofsd/apparmor",
			wantDetails: map[string]string{"error": denied},
			wantFix:     setup,
		},
		{
			name:        "the sandbox fails otherwise",
			probe:       errors.New(denied),
			wantStatus:  domain.HostCheckWarning,
			wantReason:  "virtiofsd/sandbox",
			wantDetails: map[string]string{"error": denied},
		},
		{
			// A build without `go run ./hack/build` has no virtiofsd.
			name:       "missing",
			restricts:  true,
			probe:      &fs.PathError{Op: "fork/exec", Path: "/opt/cago/virtiofsd", Err: fs.ErrNotExist},
			wantStatus: domain.HostCheckWarning,
			wantReason: "virtiofsd/missing",
			wantDetails: map[string]string{
				"error": "fork/exec /opt/cago/virtiofsd: file does not exist",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := platform.CheckVirtiofsd(t.Context(), tt.restricts, func(context.Context) error { return tt.probe })
			assert.Equal(t, c.Name, "virtiofsd")
			assert.Equal(t, c.Status, tt.wantStatus)
			assert.Equal(t, c.Reason, tt.wantReason)
			assert.DeepEqual(t, c.Details, tt.wantDetails)
			assert.DeepEqual(t, c.Fix, tt.wantFix)
		})
	}
}

func TestCheckSecretService(t *testing.T) {
	t.Parallel()
	installKeyring := []domain.HostFix{
		{Label: "Debian, Ubuntu", Command: "sudo apt install gnome-keyring"},
		{Label: "Fedora", Command: "sudo dnf install gnome-keyring"},
		{Label: "Arch Linux", Command: "sudo pacman -S gnome-keyring"},
		{Label: "openSUSE", Command: "sudo zypper install gnome-keyring"},
	}
	const noBus = "dbus: couldn't determine address of session bus"
	tests := []struct {
		name        string
		available   bool
		probe       error
		wantStatus  domain.HostCheckStatus
		wantReason  domain.HostCheckReason
		wantDetails map[string]string
		wantFix     []domain.HostFix
	}{
		{
			name:       "available",
			available:  true,
			wantStatus: domain.HostCheckPassed,
			wantReason: "secret-service/ok",
		},
		{
			// A server without a desktop, logged in over SSH.
			name:        "no session bus",
			probe:       errors.New(noBus),
			wantStatus:  domain.HostCheckFailed,
			wantReason:  "secret-service/no-session-bus",
			wantDetails: map[string]string{"error": noBus},
		},
		{
			name:       "nothing provides it",
			wantStatus: domain.HostCheckFailed,
			wantReason: "secret-service/missing",
			wantFix:    installKeyring,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := platform.CheckSecretService(t.Context(), func(context.Context) (bool, error) { return tt.available, tt.probe })
			assert.Equal(t, c.Name, "secret-service")
			assert.Equal(t, c.Status, tt.wantStatus)
			assert.Equal(t, c.Reason, tt.wantReason)
			assert.DeepEqual(t, c.Details, tt.wantDetails)
			assert.DeepEqual(t, c.Fix, tt.wantFix)
		})
	}
}

func TestCheckPing(t *testing.T) {
	t.Parallel()
	allow := []domain.HostFix{{
		Label:   "Linux",
		Command: "echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/90-cago-ping.conf && sudo sysctl --system",
	}}
	tests := []struct {
		name        string
		groupRange  string
		readErr     error
		groups      []int
		wantStatus  domain.HostCheckStatus
		wantReason  domain.HostCheckReason
		wantDetails map[string]string
		wantFix     []domain.HostFix
	}{
		{
			// systemd's default
			name:       "every group",
			groupRange: "0\t2147483647\n",
			groups:     []int{1000},
			wantStatus: domain.HostCheckPassed,
			wantReason: "ping/ok",
		},
		{
			name:       "one of the user's groups",
			groupRange: "27\t27\n",
			groups:     []int{1000, 27},
			wantStatus: domain.HostCheckPassed,
			wantReason: "ping/ok",
		},
		{
			// the kernel's default
			name:        "no group",
			groupRange:  "1\t0\n",
			groups:      []int{1000},
			wantStatus:  domain.HostCheckWarning,
			wantReason:  "ping/not-permitted",
			wantDetails: map[string]string{"range": "1 0"},
			wantFix:     allow,
		},
		{
			name:        "not the user's groups",
			groupRange:  "27\t27\n",
			groups:      []int{1000},
			wantStatus:  domain.HostCheckWarning,
			wantReason:  "ping/not-permitted",
			wantDetails: map[string]string{"range": "27 27"},
			wantFix:     allow,
		},
		{
			name:        "unreadable",
			readErr:     errors.New("open /proc/sys/net/ipv4/ping_group_range: no such file or directory"),
			groups:      []int{1000},
			wantStatus:  domain.HostCheckWarning,
			wantReason:  "ping/unknown",
			wantDetails: map[string]string{"error": "open /proc/sys/net/ipv4/ping_group_range: no such file or directory"},
		},
		{
			name:        "unparsable",
			groupRange:  "everyone\n",
			groups:      []int{1000},
			wantStatus:  domain.HostCheckWarning,
			wantReason:  "ping/unknown",
			wantDetails: map[string]string{"error": `cannot read net.ipv4.ping_group_range "everyone"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := platform.CheckPing(func() (string, error) { return tt.groupRange, tt.readErr }, tt.groups)
			assert.Equal(t, c.Name, "ping")
			assert.Equal(t, c.Status, tt.wantStatus)
			assert.Equal(t, c.Reason, tt.wantReason)
			assert.DeepEqual(t, c.Details, tt.wantDetails)
			assert.DeepEqual(t, c.Fix, tt.wantFix)
		})
	}
}

func TestCheckQEMU_FixInstallsTheHostsArchitecture(t *testing.T) {
	t.Parallel()
	missing := func(context.Context, string) (string, error) { return "", errors.New("not found") }

	x86 := platform.CheckQEMU(t.Context(), "amd64", missing)
	arm := platform.CheckQEMU(t.Context(), "arm64", missing)

	assert.DeepEqual(t, x86.Fix, []domain.HostFix{
		{Label: "Debian, Ubuntu", Command: "sudo apt install qemu-system-x86 qemu-utils ovmf"},
		{Label: "Fedora", Command: "sudo dnf install qemu-kvm"},
		{Label: "Arch Linux", Command: "sudo pacman -S qemu-base edk2-ovmf"},
		{Label: "openSUSE", Command: "sudo zypper install qemu-x86 qemu-tools qemu-ovmf-x86_64"},
	})
	assert.DeepEqual(t, arm.Fix, []domain.HostFix{
		{Label: "Debian, Ubuntu", Command: "sudo apt install qemu-system-arm qemu-utils qemu-efi-aarch64"},
		{Label: "Fedora", Command: "sudo dnf install qemu-kvm"},
		{Label: "Arch Linux", Command: "sudo pacman -S qemu-system-aarch64 qemu-img edk2-aarch64"},
		{Label: "openSUSE", Command: "sudo zypper install qemu-arm qemu-tools qemu-uefi-aarch64"},
	})
}
