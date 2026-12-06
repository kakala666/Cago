// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/kakala666/cago/internal/domain"
)

// Host implements app.Host with values detected once at start-up. A language
// or time zone that could not be detected is the zero value, which leaves the
// Machine on the image's default.
type Host struct {
	language domain.Language
	timezone domain.Timezone
	home     domain.HostPath
	// cagosQEMU is where the QEMU that comes with Cago lies, if Machines
	// run with it (WithCagosQEMU).
	cagosQEMU string
	// virtiofsd runs Cago's virtiofsd in its sandbox; nil if cagod gave
	// none (WithVirtiofsdProbe).
	virtiofsd func(context.Context) error
}

// WithVirtiofsdProbe returns the host whose Host Checks also check, where
// Mounts can be shared over virtiofs (Linux), that Cago's virtiofsd can run
// its sandbox. probe is the one the backend is selected with (runtime/lima's
// ProbeVirtiofsd), which this package cannot import.
func (h Host) WithVirtiofsdProbe(probe func(context.Context) error) Host {
	h.virtiofsd = probe
	return h
}

// WithCagosQEMU returns the host with Machines running on the QEMU that comes
// with Cago, in dir; Check then checks it (CheckCagosQEMU).
func (h Host) WithCagosQEMU(dir string) Host {
	h.cagosQEMU = dir
	return h
}

// CheckCagosQEMU checks the QEMU that comes with Cago (WithCagosQEMU).
func (h Host) CheckCagosQEMU() domain.HostCheck { return CheckCagosQEMU(h.cagosQEMU, fileExists) }

// Language returns the host's language.
func (h Host) Language() domain.Language { return h.language }

// Timezone returns the host's time zone.
func (h Host) Timezone() domain.Timezone { return h.timezone }

// HomeDir returns the host user's home directory.
func (h Host) HomeDir() domain.HostPath { return h.home }

// AvailableMemory returns the memory available now, rounded down to whole
// MiB; false where it cannot be read.
func (Host) AvailableMemory() (domain.Size, bool) {
	bytes, ok := availableMemory()
	if !ok || bytes < 1<<20 {
		return domain.Size{}, false
	}
	return domain.MiB(bytes >> 20), true
}

// Check runs the Host Checks of this platform, and of the QEMU that comes
// with Cago if Machines run with it.
func (h Host) Check(ctx context.Context) []domain.HostCheck {
	checks := hostChecks(ctx, h.virtiofsd)
	if h.cagosQEMU != "" {
		checks = append(checks, h.CheckCagosQEMU())
	}
	return checks
}

// MemAvailableFromMeminfo reads MemAvailable from Linux's /proc/meminfo,
// rounded down to whole MiB. Kernels before 3.14 do not report it.
func MemAvailableFromMeminfo(meminfo string) (domain.Size, bool) {
	for line := range strings.Lines(meminfo) {
		rest, ok := strings.CutPrefix(line, "MemAvailable:")
		if !ok {
			continue
		}
		kb, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
		if err != nil || kb < 1024 {
			return domain.Size{}, false
		}
		return domain.MiB(kb >> 10), true
	}
	return domain.Size{}, false
}

// MemAvailableFromVMStat reads the available memory from the output of
// macOS's vm_stat, rounded down to whole MiB. vm_stat reports counts in pages
// and the page size in its first line. Available memory is the free,
// inactive and speculative pages: the ones the kernel can hand out without
// swapping (vm_stat lists speculative pages apart from free ones).
func MemAvailableFromVMStat(vmStat string) (domain.Size, bool) {
	const header = "Mach Virtual Memory Statistics: (page size of "
	var pageSize uint64
	counts := map[string]uint64{}
	for line := range strings.Lines(vmStat) {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, header); ok {
			n, err := strconv.ParseUint(strings.TrimSuffix(rest, " bytes)"), 10, 64)
			if err != nil {
				return domain.Size{}, false
			}
			pageSize = n
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch name {
		case "Pages free", "Pages inactive", "Pages speculative":
			n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(value), "."), 10, 64)
			if err != nil {
				return domain.Size{}, false
			}
			counts[name] = n
		}
	}
	if pageSize == 0 || len(counts) != 3 {
		return domain.Size{}, false
	}
	pages := counts["Pages free"] + counts["Pages inactive"] + counts["Pages speculative"]
	bytes := pages * pageSize
	if bytes < 1<<20 {
		return domain.Size{}, false
	}
	return domain.MiB(bytes >> 20), true
}

// DetectHost reads the host's language, time zone and home directory.
func DetectHost() (Host, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Host{}, err
	}
	h, err := domain.ParseHostPath(home)
	if err != nil {
		return Host{}, err
	}
	return Host{language: detectLanguage(), timezone: detectTimezone(), home: h}, nil
}

// LanguageFromLocaleName converts a Windows locale name ("zh-CN",
// "zh-Hans-CN") or a POSIX locale ("zh_CN.UTF-8", "de_DE@euro") to a Language.
// "C", "POSIX" and unrecognized names give the zero Language.
func LanguageFromLocaleName(s string) domain.Language {
	s, _, _ = strings.Cut(s, "@")
	s, _, _ = strings.Cut(s, ".")
	parts := strings.Split(strings.ReplaceAll(s, "-", "_"), "_")
	if len(parts) == 3 && len(parts[1]) == 4 { // drop a script subtag such as "Hans"
		parts = []string{parts[0], parts[2]}
	}
	if len(parts) != 2 {
		return domain.Language{}
	}
	lang, err := domain.ParseLanguage(parts[0] + "_" + parts[1])
	if err != nil {
		return domain.Language{}
	}
	return lang
}

// TimezoneFromWindows converts a Windows time zone ID ("China Standard Time")
// to its canonical IANA zone using CLDR data; unknown IDs give the zero value.
func TimezoneFromWindows(id string) domain.Timezone {
	tz, err := domain.ParseTimezone(windowsZones[id])
	if err != nil {
		return domain.Timezone{}
	}
	return tz
}

// TimezoneFromZoneinfoPath extracts the zone from a path such as
// "/usr/share/zoneinfo/Asia/Shanghai", the target of /etc/localtime.
func TimezoneFromZoneinfoPath(p string) domain.Timezone {
	const marker = "/zoneinfo/"
	i := strings.LastIndex(p, marker)
	if i < 0 {
		return domain.Timezone{}
	}
	tz, err := domain.ParseTimezone(p[i+len(marker):])
	if err != nil {
		return domain.Timezone{}
	}
	return tz
}
