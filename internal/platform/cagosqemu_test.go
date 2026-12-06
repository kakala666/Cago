// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform_test

import (
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/platform"
)

// filesIn is a file probe that finds only the given files of dir.
func filesIn(dir string, names ...string) func(string) bool {
	present := map[string]bool{}
	for _, n := range names {
		present[filepath.Join(dir, filepath.FromSlash(n))] = true
	}
	return func(path string) bool { return present[path] }
}

func TestCheckCagosQEMU(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("C:", "Cago", "qemu")
	fetch := []domain.HostFix{{Label: "Cago source tree", Command: "go run ./hack/build"}}
	tests := []struct {
		name        string
		exists      func(string) bool
		wantStatus  domain.HostCheckStatus
		wantReason  domain.HostCheckReason
		wantDetails map[string]string
		wantFix     []domain.HostFix
	}{
		{
			name:       "complete",
			exists:     filesIn(dir, "qemu-system-x86_64.exe", "qemu-img.exe", "share/edk2-x86_64-code.fd"),
			wantStatus: domain.HostCheckPassed, wantReason: "cagos-qemu/ok",
			wantDetails: map[string]string{"dir": dir},
		},
		{
			// e.g. a development build that did not fetch it
			name:       "missing",
			exists:     filesIn(dir),
			wantStatus: domain.HostCheckFailed, wantReason: "cagos-qemu/missing",
			wantDetails: map[string]string{"dir": dir}, wantFix: fetch,
		},
		{
			// e.g. a release package not unpacked in full
			name:       "incomplete",
			exists:     filesIn(dir, "qemu-system-x86_64.exe"),
			wantStatus: domain.HostCheckFailed, wantReason: "cagos-qemu/incomplete",
			wantDetails: map[string]string{"dir": dir, "missing": "qemu-img.exe, share/edk2-x86_64-code.fd"},
			wantFix:     fetch,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := platform.CheckCagosQEMU(dir, tt.exists)
			assert.Equal(t, c.Name, "cagos-qemu")
			assert.Equal(t, c.Status, tt.wantStatus)
			assert.Equal(t, c.Reason, tt.wantReason)
			assert.DeepEqual(t, c.Details, tt.wantDetails)
			assert.DeepEqual(t, c.Fix, tt.wantFix)
		})
	}
}
