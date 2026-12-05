// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package platform

import (
	"os"
	"path/filepath"

	"github.com/kakala666/cago/internal/domain"
)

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
