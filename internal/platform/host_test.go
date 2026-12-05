// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/platform"
)

var _ app.Host = platform.Host{}

func TestLanguageFromLocaleName(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"zh-CN":       "zh_CN.UTF-8", // Windows
		"zh-Hans-CN":  "zh_CN.UTF-8", // Windows, with a script subtag
		"en-US":       "en_US.UTF-8",
		"zh_CN.UTF-8": "zh_CN.UTF-8", // Unix LANG
		"de_DE@euro":  "de_DE.UTF-8",
		"C":           "",
		"POSIX":       "",
		"":            "",
		"klingon":     "",
	}
	for input, want := range tests {
		assert.Equal(t, platform.LanguageFromLocaleName(input).String(), want, input)
	}
}

func TestTimezoneFromWindows(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]string{
		"China Standard Time":   "Asia/Shanghai",
		"Pacific Standard Time": "America/Los_Angeles",
		"UTC":                   "Etc/UTC",
		"Not A Real Zone":       "",
	} {
		assert.Equal(t, platform.TimezoneFromWindows(id).String(), want, id)
	}
}

func TestTimezoneFromZoneinfoPath(t *testing.T) {
	t.Parallel()
	for p, want := range map[string]string{
		"/usr/share/zoneinfo/Asia/Shanghai":                        "Asia/Shanghai",
		"/var/db/timezone/zoneinfo/America/Argentina/Buenos_Aires": "America/Argentina/Buenos_Aires",
		"/usr/share/zoneinfo.default/Europe/Berlin":                "",
		"/etc/localtime": "",
	} {
		assert.Equal(t, platform.TimezoneFromZoneinfoPath(p).String(), want, p)
	}
}

func TestMemAvailableFromMeminfo(t *testing.T) {
	t.Parallel()
	const meminfo = "MemTotal:       16314700 kB\nMemFree:          812344 kB\nMemAvailable:    3565000 kB\nBuffers:          120000 kB\n"
	free, ok := platform.MemAvailableFromMeminfo(meminfo)
	assert.Assert(t, ok)
	assert.Equal(t, free.String(), "3481MiB", "rounded down to whole MiB")

	_, ok = platform.MemAvailableFromMeminfo("MemTotal: 16314700 kB\n") // kernels before 3.14
	assert.Assert(t, !ok)
}
