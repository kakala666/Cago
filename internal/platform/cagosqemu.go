// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"

	"github.com/kakala666/cago/internal/domain"
)

// cagosQEMUFileList lists what Lima needs of the QEMU that comes with Cago
// (its Windows x64 build, docs/ARCHITECTURE.md §4), one path a line: QEMU,
// qemu-img, and the UEFI firmware, which Lima looks for in share/ beside
// QEMU. QEMU's DLLs lie beside it too; they are not listed one by one. The
// release workflow checks the Windows package against the same file.
//
//go:embed cagos-qemu-files.txt
var cagosQEMUFileList string

var cagosQEMUFiles = strings.Fields(cagosQEMUFileList)

// CheckCagosQEMU checks that the QEMU that comes with Cago is complete in dir.
// Where Cago brings its own QEMU it uses no other, so a failure keeps
// Machines from starting. exists reports whether a file is there.
func CheckCagosQEMU(dir string, exists func(path string) bool) domain.HostCheck {
	var missing []string
	for _, f := range cagosQEMUFiles {
		if !exists(filepath.Join(dir, filepath.FromSlash(f))) {
			missing = append(missing, f)
		}
	}
	fail := func(reason domain.HostCheckReason, details map[string]string) domain.HostCheck {
		return domain.HostCheck{
			Name: "cagos-qemu", Status: domain.HostCheckFailed, Reason: reason, Details: details,
			// The release package has it; a development build fetches it.
			Fix: []domain.HostFix{{Label: "Cago source tree", Command: "go run ./hack/build"}},
		}
	}
	switch len(missing) {
	case 0:
		return domain.HostCheck{
			Name: "cagos-qemu", Status: domain.HostCheckPassed, Reason: domain.CagosQEMUOK,
			Details: map[string]string{"dir": dir},
		}
	case len(cagosQEMUFiles):
		return fail(domain.CagosQEMUMissing, map[string]string{"dir": dir})
	default:
		return fail(domain.CagosQEMUIncomplete, map[string]string{"dir": dir, "missing": strings.Join(missing, ", ")})
	}
}

// fileExists reports whether path is a regular file.
func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}
