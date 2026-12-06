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

func TestMemAvailableFromVMStat(t *testing.T) {
	t.Parallel()
	// vm_stat on an Apple Silicon Mac: 16 KiB pages, counts in pages.
	const appleSilicon = `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                               13490.
Pages active:                            228497.
Pages inactive:                          224835.
Pages speculative:                         3209.
Pages throttled:                              0.
Pages wired down:                        105064.
Pages purgeable:                           5213.
"Translation faults":                 489470614.
Pages copy-on-write:                   21419555.
Pages zero filled:                    262620618.
Pages reactivated:                      9447452.
Pages purged:                           2134524.
File-backed pages:                       107346.
Anonymous pages:                         349195.
Pages stored in compressor:              496598.
Pages occupied by compressor:            136012.
Decompressions:                        12128399.
Compressions:                          18143066.
Pageins:                               13066617.
Pageouts:                                170245.
Swapins:                                 288914.
Swapouts:                                375803.
`
	free, ok := platform.MemAvailableFromVMStat(appleSilicon)
	assert.Assert(t, ok)
	// free + inactive + speculative = 241534 pages of 16 KiB = 3773.97 MiB.
	assert.Equal(t, free.String(), "3773MiB", "rounded down to whole MiB")

	// vm_stat on an Intel Mac: 4 KiB pages.
	const intel = `Mach Virtual Memory Statistics: (page size of 4096 bytes)
Pages free:                               52345.
Pages active:                           1023456.
Pages inactive:                          987654.
Pages speculative:                        12001.
Pages throttled:                              0.
Pages wired down:                        456789.
Pages purgeable:                          34567.
`
	free, ok = platform.MemAvailableFromVMStat(intel)
	assert.Assert(t, ok)
	// 52345 + 987654 + 12001 = 1052000 pages of 4 KiB = 4109.375 MiB.
	assert.Equal(t, free.String(), "4109MiB")
}

func TestMemAvailableFromVMStatRejectsIncompleteOutput(t *testing.T) {
	t.Parallel()
	for name, out := range map[string]string{
		"empty":             "",
		"no page size":      "Pages free: 13490.\nPages inactive: 224835.\nPages speculative: 3209.\n",
		"no inactive count": "Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free: 13490.\nPages speculative: 3209.\n",
		"garbled count":     "Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free: lots.\nPages inactive: 224835.\nPages speculative: 3209.\n",
	} {
		_, ok := platform.MemAvailableFromVMStat(out)
		assert.Assert(t, !ok, name)
	}
}
