// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package platform

import (
	"os"
	"path/filepath"

	"github.com/kakala666/cago/internal/domain"
)

// availableMemory reads /proc/meminfo; it does not exist on macOS.
func availableMemory() (uint64, bool) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	free, ok := MemAvailableFromMeminfo(string(data))
	return free.Bytes(), ok
}

func detectLanguage() domain.Language {
	for _, v := range []string{"LC_ALL", "LANG"} {
		if s := os.Getenv(v); s != "" {
			return LanguageFromLocaleName(s)
		}
	}
	return domain.Language{}
}

func detectTimezone() domain.Timezone {
	if tz, err := domain.ParseTimezone(os.Getenv("TZ")); err == nil && !tz.FollowsHost() {
		return tz
	}
	target, err := filepath.EvalSymlinks("/etc/localtime")
	if err != nil {
		return domain.Timezone{}
	}
	return TimezoneFromZoneinfoPath(target)
}
