// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
)

func TestDoctor_WHPXNotEnabledSaysHowToEnableItAndToRestart(t *testing.T) {
	t.Parallel()
	r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{{
		Name: "whpx", Status: domain.HostCheckFailed, Reason: "whpx/not-enabled",
		Fix: []domain.HostFix{{
			Label:   "PowerShell (Administrator)",
			Command: "Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All",
		}},
	}}})

	res := r.run(t, "", i18n.English, "doctor")

	assert.Equal(t, res.code, 1, res.stderr)
	assert.Equal(t, res.stdout, `[FAIL] Windows Hypervisor Platform: not enabled; QEMU needs it to run machines. Enable it, then restart Windows.
    To fix it, run the command for your system:
      PowerShell (Administrator): Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All

1 check failed: machines cannot run until it is fixed.
`)

	res = r.run(t, "", i18n.Chinese, "doctor")

	assert.Equal(t, res.code, 1, res.stderr)
	assert.Equal(t, res.stdout, `[失败] Windows 虚拟机监控程序平台：没有启用，QEMU 需要它来运行机器。启用后需要重启 Windows。
    修复方法，运行与你的系统对应的命令：
      PowerShell (Administrator)：Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All

有 1 项检查失败，修复之前无法运行机器。
`)
}

func TestDoctor_CagosQEMUMissingSaysHowToGetIt(t *testing.T) {
	t.Parallel()
	r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{{
		Name: "cagos-qemu", Status: domain.HostCheckFailed, Reason: "cagos-qemu/missing",
		Details: map[string]string{"dir": `C:\Cago\qemu`},
		Fix:     []domain.HostFix{{Label: "Cago source tree", Command: "go run ./hack/build"}},
	}}})

	res := r.run(t, "", i18n.English, "doctor")

	assert.Equal(t, res.code, 1, res.stderr)
	assert.Equal(t, res.stdout, `[FAIL] Cago's QEMU: not found in C:\Cago\qemu. Cago runs machines only with its own QEMU, not one installed on the host. `+
		`Download the Cago release package again and unpack all of it, or, building Cago from source, fetch it with go run ./hack/build.
    To fix it, run the command for your system:
      Cago source tree: go run ./hack/build

1 check failed: machines cannot run until it is fixed.
`)

	res = r.run(t, "", i18n.Chinese, "doctor")

	assert.Equal(t, res.code, 1, res.stderr)
	assert.Equal(t, res.stdout, `[失败] Cago 自带的 QEMU：在 C:\Cago\qemu 里没有找到。Cago 只用自带的 QEMU 运行机器，不用宿主上装的。`+
		`请重新下载 Cago 的发布包并完整解压；如果从源码构建 Cago，用 go run ./hack/build 取得它。
    修复方法，运行与你的系统对应的命令：
      Cago source tree：go run ./hack/build

有 1 项检查失败，修复之前无法运行机器。
`)
}

func TestStart_FailedHostCheckSaysWhatIsWrongAndToRunDoctor(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	r.runtime.FailStart(&app.HostCheckError{Check: domain.HostCheck{
		Name: "cagos-qemu", Status: domain.HostCheckFailed, Reason: "cagos-qemu/incomplete",
		Details: map[string]string{"dir": `C:\Cago\qemu`, "missing": "qemu-img.exe"},
	}})

	res := r.run(t, "", i18n.English, "start", "work")

	assert.Equal(t, res.code, 1, res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, `Machines cannot run on this host. Cago's QEMU: C:\Cago\qemu lacks qemu-img.exe. `+
		`Cago runs machines only with its own QEMU`), res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, "Run cago doctor for how to fix it."), res.stderr)

	res = r.run(t, "", i18n.Chinese, "start", "work")

	assert.Equal(t, res.code, 1, res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, `这台宿主机无法运行机器。Cago 自带的 QEMU：C:\Cago\qemu 里缺少 qemu-img.exe。`), res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, "运行 cago doctor 查看修复方法。"), res.stderr)
}

func TestDoctor_CagosQEMUOutcomes(t *testing.T) {
	t.Parallel()
	incomplete := domain.HostCheck{
		Name: "cagos-qemu", Status: domain.HostCheckFailed, Reason: "cagos-qemu/incomplete",
		Details: map[string]string{"dir": `C:\Cago\qemu`, "missing": "qemu-img.exe, share/edk2-x86_64-code.fd"},
	}
	ok := domain.HostCheck{
		Name: "cagos-qemu", Status: domain.HostCheckPassed, Reason: "cagos-qemu/ok",
		Details: map[string]string{"dir": `C:\Cago\qemu`},
	}
	tests := []struct {
		name  string
		check domain.HostCheck
		lang  i18n.Lang
		want  string
	}{
		{
			"incomplete", incomplete, i18n.English,
			`[FAIL] Cago's QEMU: C:\Cago\qemu lacks qemu-img.exe, share/edk2-x86_64-code.fd. ` +
				"Cago runs machines only with its own QEMU, not one installed on the host. " +
				"Download the Cago release package again and unpack all of it, or, building Cago from source, fetch it with go run ./hack/build.\n",
		},
		{
			"incomplete zh", incomplete, i18n.Chinese,
			`[失败] Cago 自带的 QEMU：C:\Cago\qemu 里缺少 qemu-img.exe, share/edk2-x86_64-code.fd。` +
				"Cago 只用自带的 QEMU 运行机器，不用宿主上装的。请重新下载 Cago 的发布包并完整解压；如果从源码构建 Cago，用 go run ./hack/build 取得它。\n",
		},
		{"ok", ok, i18n.English, `[ok] Cago's QEMU: complete, in C:\Cago\qemu` + "\n"},
		{"ok zh", ok, i18n.Chinese, `[通过] Cago 自带的 QEMU：完整，位于 C:\Cago\qemu` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{tt.check}})
			res := r.run(t, "", tt.lang, "doctor")
			first, _, _ := strings.Cut(res.stdout, "\n")
			assert.Equal(t, first+"\n", tt.want)
		})
	}
}

func TestDoctor_WHPXOutcomes(t *testing.T) {
	t.Parallel()
	noHypervisor := domain.HostCheck{Name: "whpx", Status: domain.HostCheckFailed, Reason: "whpx/no-hypervisor"}
	unknown := domain.HostCheck{
		Name: "whpx", Status: domain.HostCheckWarning, Reason: "whpx/unknown",
		Details: map[string]string{"error": "WHvGetCapability: HRESULT 0x80004005"},
	}
	ready := domain.HostCheck{Name: "whpx", Status: domain.HostCheckPassed, Reason: "whpx/ok"}
	tests := []struct {
		name  string
		check domain.HostCheck
		lang  i18n.Lang
		want  string
	}{
		{
			"no hypervisor", noHypervisor, i18n.English,
			"[FAIL] Windows Hypervisor Platform: enabled, but the hypervisor is not running. If you enabled it just now, restart Windows. " +
				"Otherwise the hypervisor may be turned off at boot (turn it on with bcdedit /set hypervisorlaunchtype auto, then restart), " +
				"or virtualization (Intel VT-x, AMD-V) may be off in the firmware (BIOS/UEFI) settings.\n",
		},
		{
			"no hypervisor zh", noHypervisor, i18n.Chinese,
			"[失败] Windows 虚拟机监控程序平台：已启用，但虚拟机监控程序没有运行。如果刚刚启用，请重启 Windows；" +
				"否则可能是启动时关闭了虚拟机监控程序（用 bcdedit /set hypervisorlaunchtype auto 打开后重启），或者固件（BIOS/UEFI）设置里关闭了虚拟化（Intel VT-x、AMD-V）。\n",
		},
		{
			"unknown", unknown, i18n.English,
			"[WARN] Windows Hypervisor Platform: could not tell whether it is enabled: WHvGetCapability: HRESULT 0x80004005\n",
		},
		{
			"unknown zh", unknown, i18n.Chinese,
			"[警告] Windows 虚拟机监控程序平台：无法确定是否已启用：WHvGetCapability: HRESULT 0x80004005\n",
		},
		{"ready", ready, i18n.English, "[ok] Windows Hypervisor Platform: enabled and running\n"},
		{"ready zh", ready, i18n.Chinese, "[通过] Windows 虚拟机监控程序平台：已启用，正在运行\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{tt.check}})
			res := r.run(t, "", tt.lang, "doctor")
			first, _, _ := strings.Cut(res.stdout, "\n")
			assert.Equal(t, first+"\n", tt.want)
		})
	}
}
