// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"
)

// virtiofsdThat is a virtiofsd probe that answers err.
func virtiofsdThat(err error) func(context.Context) error {
	return func(context.Context) error { return err }
}

func TestSelectBackend_PicksTheVMAndMountTypeForTheHost(t *testing.T) {
	t.Parallel()
	sandboxDenied := errors.New("Error entering sandbox: CleanMount(Permission denied)")
	for _, tc := range []struct {
		name      string
		host      HostInfo
		virtiofsd error
		want      Backend
	}{
		{
			// QEMU on Windows has no virtiofs (ADR-0013), and needs Cago's
			// own QEMU build (ARCHITECTURE §4).
			name: "windows", host: HostInfo{OS: "windows", Arch: "amd64"},
			want: Backend{VMType: "qemu", MountType: "reverse-sshfs", CagosQEMU: true},
		},
		{
			name: "linux with a usable virtiofsd", host: HostInfo{OS: "linux", Arch: "amd64"},
			want: Backend{VMType: "qemu", MountType: "virtiofs"},
		},
		{
			name: "linux arm64 with a usable virtiofsd", host: HostInfo{OS: "linux", Arch: "arm64"},
			want: Backend{VMType: "qemu", MountType: "virtiofs"},
		},
		{
			// e.g. Ubuntu 24.04's AppArmor before `sudo cago setup`.
			name: "linux where virtiofsd cannot enter its sandbox", host: HostInfo{OS: "linux", Arch: "amd64"},
			virtiofsd: sandboxDenied,
			want:      Backend{VMType: "qemu", MountType: "reverse-sshfs"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := SelectBackend(t.Context(), tc.host, virtiofsdThat(tc.virtiofsd))
			assert.NilError(t, err)
			assert.DeepEqual(t, got, tc.want)
		})
	}
}
