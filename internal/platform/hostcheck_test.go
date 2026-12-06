// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform_test

import (
	"context"
	"errors"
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
		wantReason  string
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
