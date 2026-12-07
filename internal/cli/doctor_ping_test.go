// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
)

// A Linux host whose net.ipv4.ping_group_range leaves out the user's groups
// (the kernel's default) only warns: pings from machines go unanswered,
// nothing else. Doctor names the range and how to allow every group.
func TestDoctor_PingNotPermittedWarnsAndSaysHowToAllowIt(t *testing.T) {
	t.Parallel()
	r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{{
		Name: "ping", Status: domain.HostCheckWarning, Reason: domain.PingNotPermitted,
		Details: map[string]string{"range": "1 0"},
		Fix: []domain.HostFix{{
			Label:   "Linux",
			Command: "echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/90-cago-ping.conf && sudo sysctl --system",
		}},
	}}})

	res := r.run(t, "", i18n.English, "doctor")

	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, `[WARN] Ping: net.ipv4.ping_group_range (1 0) leaves out all your groups, so pings from machines go unanswered; `+
		`everything else works. Allow every group, as systemd does by default.
    To fix it, run the command for your system:
      Linux: echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/90-cago-ping.conf && sudo sysctl --system

No check failed; see the warnings above.
`)

	res = r.run(t, "", i18n.Chinese, "doctor")

	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, `[警告] Ping：net.ipv4.ping_group_range（1 0）不包含你所在的任何组，因此机器里的 ping 收不到回复，`+
		`其他功能不受影响。请像 systemd 的默认设置那样允许所有组。
    修复方法，运行与你的系统对应的命令：
      Linux：echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/90-cago-ping.conf && sudo sysctl --system

没有检查失败，请留意上面的警告。
`)
}
