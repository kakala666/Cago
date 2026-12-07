// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package i18n holds the Chinese and English texts of the CLI. Identifiers,
// API reason codes and log fields stay in English (docs/ARCHITECTURE.md §8).
package i18n

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Lang is a user interface language.
type Lang string

// Supported languages.
const (
	English Lang = "en"
	Chinese Lang = "zh"
)

// Detect picks the language: CAGO_LANG if set ("zh..." or "en..."), otherwise
// the host language (a POSIX locale name such as "zh_CN.UTF-8"), English by default.
func Detect(getenv func(string) string, hostLanguage string) Lang {
	for _, v := range []string{getenv("CAGO_LANG"), hostLanguage} {
		if l, ok := Parse(v); ok {
			return l
		}
	}
	return English
}

// Parse returns the language v names ("zh..." or "en...", as a POSIX locale
// name does), and whether it names one.
func Parse(v string) (Lang, bool) {
	switch {
	case strings.HasPrefix(v, "zh"):
		return Chinese, true
	case strings.HasPrefix(v, "en"):
		return English, true
	}
	return "", false
}

// Printer formats messages in one language.
type Printer struct {
	lang Lang
}

// New returns a Printer for lang.
func New(lang Lang) Printer { return Printer{lang: lang} }

// Lang returns the Printer's language.
func (p Printer) Lang() Lang { return p.lang }

// T formats the message key with args; an unknown key is returned as is.
func (p Printer) T(key string, args ...any) string {
	tmpl := p.Raw(key)
	if tmpl == "" {
		return key
	}
	if len(args) == 0 {
		return tmpl
	}
	return fmt.Sprintf(tmpl, args...)
}

// Raw returns the unformatted message, or "" if the key is unknown.
func (p Printer) Raw(key string) string {
	m, ok := catalog[key]
	if !ok {
		return ""
	}
	if p.lang == Chinese {
		return m.zh
	}
	return m.en
}

// Keys returns every message key.
func Keys() []string { return slices.Sorted(maps.Keys(catalog)) }

type message struct{ en, zh string }

// What a missing or incomplete Cago's QEMU means, and how to get it.
const (
	cagosQEMUOnlyEN = "Cago runs machines only with its own QEMU, not one installed on the host. " +
		"Download the Cago release package again and unpack all of it, or, building Cago from source, fetch it with go run ./hack/build."
	cagosQEMUOnlyZH = "Cago 只用自带的 QEMU 运行机器，不用宿主上装的。请重新下载 Cago 的发布包并完整解压；如果从源码构建 Cago，用 go run ./hack/build 取得它。"
)

var catalog = map[string]message{
	"machines.header":     {"NAME\tSTATUS\tIDENTITY\tCPUS\tMEMORY\tDISK\tEGRESS", "名称\t状态\t身份\tCPU\t内存\t磁盘\t出口"},
	"status.not-created":  {"never started", "从未启动"},
	"status.stopped":      {"stopped", "已停止"},
	"status.running":      {"running", "运行中"},
	"status.broken":       {"broken", "已损坏"},
	"status.unknown":      {"unknown", "未知"},
	"state.created":       {"created", "已创建"},
	"state.starting":      {"starting", "启动中"},
	"state.stopping":      {"stopping", "停止中"},
	"state.deleted":       {"deleted", "已删除"},
	"event.machine-state": {"%s: %s", "%s：%s"},
	"event.stage-failed":  {"%s: %s failed", "%s：%s失败"},
	"stage.downloading":   {"downloading the image", "下载镜像"},
	"stage.booting":       {"booting", "开机"},
	"stage.provisioning":  {"running the init scripts", "执行初始化脚本"},
	"stage.syncing":       {"syncing for the first time", "首次同步"},
	"progress.bytes":      {"%s / %s (%d%%)", "%s / %s（%d%%）"},
	"progress.files":      {"%d/%d files", "%d/%d 个文件"},

	"identities.header": {"NAME\tDESCRIPTION\tSECRETS\tMOUNTS", "名称\t说明\t机密\t挂载"},
	"templates.header":  {"NAME\tSOURCE\tTOOLS\tDESCRIPTION", "名称\t来源\t工具\t说明"},
	"tools.header":      {"NAME (* default)\tSOURCE\tVERSIONS\tREQUIRES\tDESCRIPTION", "名称（* 为默认）\t来源\t版本\t依赖\t说明"},
	"snapshots.header":  {"NAME\tCREATED\tNOTE", "名称\t创建时间\t备注"},
	"source.built-in":   {"built-in", "内置"},
	"source.user":       {"user", "用户"},

	"machine.created":  {"Created machine %s.", "已创建机器 %s。"},
	"machine.started":  {"Started machine %s.", "已启动机器 %s。"},
	"machine.stopped":  {"Stopped machine %s.", "已停止机器 %s。"},
	"machine.deleted":  {"Deleted machine %s.", "已删除机器 %s。"},
	"config.saved":     {"Saved %s; changes take effect on the next start.", "已保存 %s，下次启动时生效。"},
	"config.unchanged": {"No changes.", "没有修改。"},
	"config.kept":      {"Your edits are kept in %s.", "你的修改保存在 %s。"},
	"config.changed": {
		"Not saved: %s was changed elsewhere while you edited it, and saving would overwrite that. Run cago edit again and copy your edits over.",
		"没有保存：在你编辑期间，%s 在别处被修改过，保存会覆盖那次修改。请重新运行 cago edit，再把你的修改复制过去。",
	},
	"identity.created":         {"Created identity %s.", "已创建身份 %s。"},
	"identity.deleted":         {"Deleted identity %s.", "已删除身份 %s。"},
	"secret.prompt":            {"Value for %s (input hidden): ", "请输入 %s 的值（输入不会显示）："},
	"secret.saved":             {"Saved secret %s.", "已保存机密 %s。"},
	"secret.deleted":           {"Deleted secret %s.", "已删除机密 %s。"},
	"secret.proxy-password":    {"proxy password", "代理密码"},
	"secret.proxy-or-identity": {"--proxy and --identity cannot be used together.", "--proxy 和 --identity 不能同时使用。"},
	"secret.no-arg": {
		"Do not pass a secret value as an argument: it would stay in your shell history. Enter it when prompted, or pipe it in.",
		"不要把机密的值写在命令参数里：它会留在 shell 历史记录中。请在提示时输入，或通过管道传入。",
	},
	"snapshot.created":  {"Created snapshot %s.", "已创建快照 %s。"},
	"snapshot.restored": {"Restored snapshot %s.", "已恢复到快照 %s。"},
	"snapshot.note-ignored": {
		"The note was not saved: this cagod is from an older Cago, without notes.",
		"备注没有保存：这个 cagod 来自旧版 Cago，不支持备注。",
	},
	"snapshot.deleted": {"Deleted snapshot %s.", "已删除快照 %s。"},
	"version":          {"cago %s (lima %s)", "cago %s（lima %s）"},

	"cagod.starting": {"cagod is not running; starting it in the background...", "cagod 没有在运行，正在后台启动……"},
	"cagod.version-mismatch": {
		"Warning: cago %s is talking to cagod %s. To restart cagod, stop the process whose ID is in %s; the next cago command starts it again.",
		"警告：cago %s 连接的 cagod 版本是 %s。要重启 cagod，请结束进程号记录在 %s 中的进程，下一条 cago 命令会重新启动它。",
	},
	"error.cagod-start":  {"Could not start cagod: %v. Its log: %s", "无法启动 cagod：%v。日志：%s"},
	"error.cagod-exited": {"cagod exited while starting: %v. See its log: %s", "cagod 在启动过程中退出了：%v。请查看日志：%s"},
	"error.cagod-timeout": {
		"cagod did not become ready within %v. See its log: %s",
		"cagod 在 %v 内没有就绪。请查看日志：%s",
	},

	"error.cagod-unavailable": {"Cannot reach cagod. Is it running?", "无法连接 cagod，它是否在运行？"},
	"error.not-found":         {"%s does not exist.", "%s 不存在。"},
	"error.already-exists":    {"%s already exists.", "%s 已存在。"},
	"error.reserved":          {"\"%s\" is a reserved word and cannot be used as a name.", "“%s”是保留字，不能用作名称。"},

	// An operation that needs a stopped Machine, by the Machine's status:
	// each a sentence of its own, as a status's label does not read well
	// within one. Only the Snapshot operations need it.
	"error.machine-state.not-created": {
		"Machine %s has never been started, so it has no disk to snapshot yet; start it once first.",
		"机器 %s 从未启动过，还没有可以拍快照的磁盘，请先启动一次。",
	},
	"error.machine-state.running":  {"Machine %s is running; stop it first.", "机器 %s 正在运行，请先停止它。"},
	"error.machine-state.starting": {"Machine %s is starting; stop it once it has started.", "机器 %s 正在启动，请等它启动后再停止。"},
	"error.machine-state.stopping": {"Machine %s is stopping; try again once it has stopped.", "机器 %s 正在停止，请等它停止后再试。"},
	"error.machine-state.broken":   {"Machine %s is broken; this needs it stopped.", "机器 %s 已损坏，此操作需要机器处于停止状态。"},

	// What does not exist, by its kind (domain.EntryKind).
	"error.not-found.machine":  {"Machine %s does not exist.", "机器 %s 不存在。"},
	"error.not-found.identity": {"Identity %s does not exist.", "身份 %s 不存在。"},
	"error.not-found.snapshot": {"Snapshot %s does not exist.", "快照 %s 不存在。"},
	"error.not-found.template": {"Template %s does not exist.", "模板 %s 不存在。"},
	"error.not-found.tool":     {"Tool %s does not exist.", "工具 %s 不存在。"},
	"error.not-found.secret":   {"Secret %s does not exist.", "机密 %s 不存在。"},

	"error.invalid-name": {
		"Invalid name \"%s\": use 1-32 letters, digits and '-', starting with a letter and not ending with '-'.",
		"名称“%s”无效：只能使用 1～32 个字母、数字和“-”，以字母开头，且不能以“-”结尾。",
	},
	"error.secrets-left": {
		"Machine %[1]s was deleted, but its secrets could not be removed: %[2]s " +
			"Remove them by hand in the system's credential store (Windows Credential Manager, macOS Keychain, or the Secret Service on Linux): " +
			"the entries whose names contain machine/%[1]s/ or proxy/%[1]s/.",
		"机器 %[1]s 已删除，但它的机密没能清理：%[2]s" +
			"请在系统凭据存储（Windows 凭据管理器、macOS 钥匙串或 Linux 的 Secret Service）中手动删除名称含有 machine/%[1]s/ 或 proxy/%[1]s/ 的条目。",
	},
	"warning.proxy-password-left": {
		"The settings of machine %[1]s were saved, but the old proxy password, which the new settings no longer use, could not be removed: %[2]s " +
			"Remove it by hand in the system's credential store (Windows Credential Manager, macOS Keychain, or the Secret Service on Linux): " +
			"the entry whose name contains proxy/%[1]s/.",
		"机器 %[1]s 的设置已保存，但新设置不再使用的旧代理密码没能删除：%[2]s" +
			"请在系统凭据存储（Windows 凭据管理器、macOS 钥匙串或 Linux 的 Secret Service）中手动删除名称含有 proxy/%[1]s/ 的条目。",
	},
	"name.empty":                  {"Enter a name.", "请输入名称。"},
	"name.invalid-char":           {"Use only letters, digits and '-'.", "只能使用字母、数字和“-”。"},
	"name.must-start-with-letter": {"The name must start with a letter.", "名称必须以字母开头。"},
	"name.ends-with-hyphen":       {"The name cannot end with '-'.", "名称不能以“-”结尾。"},
	"name.too-long":               {"Use at most 32 characters.", "最多 32 个字符。"},
	"error.machine-state":         {"This needs machine %s to be stopped.", "此操作需要机器 %s 处于停止状态。"},
	"error.missing-secret":        {"Secret %s of %s %s has no value. Set it with: cago secret set", "%[2]s %[3]s 的机密 %[1]s 还没有值，请用 cago secret set 设置"},
	"error.identity-in-use":       {"Identity %s is still used by: %s", "身份 %s 仍被这些机器使用：%s"},
	"error.machines-running":      {"Stop these machines first: %s", "请先停止这些机器：%s"},
	"setup.none":                  {"This host needs no setup.", "这台宿主机不需要额外设置。"},
	"setup.done":                  {"Set up: %s", "已设置：%s"},
	"storage.moved": {
		"Moved the images and machine disks to %s.",
		"已把镜像和机器磁盘搬到 %s。",
	},
	"settings.storage-dir": {"# The storage in effect: %s", "# 生效的存放位置：%s"},
	"settings.saved":       {"Saved the settings.", "已保存设置。"},
	"settings.changed": {
		"Not saved: the settings were changed elsewhere while you edited them, and saving would overwrite that. Run cago settings edit again and copy your edits over.",
		"没有保存：在你编辑期间，设置在别处被修改过，保存会覆盖那次修改。请重新运行 cago settings edit，再把你的修改复制过去。",
	},
	"settings.move-storage": {
		"To move the images and machine disks elsewhere, run: cago storage move DIR",
		"要把镜像和机器磁盘搬到别处，请运行：cago storage move 目录",
	},
	"error.cagod-too-old": {
		"This cagod is too old for this command: it is from an older Cago. To restart cagod, stop the process whose ID is in %s; the next cago command starts it again.",
		"cagod 版本过旧，不支持这条命令。要重启 cagod，请结束进程号记录在 %s 中的进程，下一条 cago 命令会重新启动它。",
	},
	"error.not-running": {"Machine %s is not running. Start it with: cago start %[1]s", "机器 %s 没有在运行。请用 cago start %[1]s 启动。"},
	"error.snapshot-note": {
		"Snapshot %s of machine %s was taken, but its note could not be saved.",
		"已创建机器 %[2]s 的快照 %[1]s，但备注没有保存。",
	},
	"error.machine-unreachable": {
		"Cannot connect to machine %s: %s",
		"连不上机器 %s：%s",
	},
	"error.host-key-mismatch": {
		"The SSH server where machine %s should be presented host key %s, not the one pinned when it first booted (%s). Another program may be using its port; nothing was sent to it. Restart the machine with: cago stop %[1]s && cago start %[1]s",
		"机器 %s 的位置上的 SSH 服务出示的主机密钥是 %s，与机器首次开机时固定的密钥（%s）不符。可能有别的程序占用了它的端口；没有向它发送任何内容。请重启机器：cago stop %[1]s && cago start %[1]s",
	},
	"error.session-lost": {
		"The session in machine %s ended without an exit code (did the machine stop?)",
		"机器 %s 里的会话没有返回退出码就断开了（机器是否已停止？）",
	},
	"error.offline-tools": {
		"Machine %s is offline, but its image lacks these tools, which it would have to download: %s. Use the golden image, remove them from tools, or allow its network.",
		"机器 %s 处于离线模式，但镜像里没有以下工具，需要联网下载：%s。请改用黄金镜像、从 tools 中去掉它们，或者放开它的网络。",
	},
	"ports.header": {"PROTOCOL\tMACHINE\tHOST", "协议\t机器内\t宿主机"},
	"ports.failed": {"failed: %s", "失败：%s"},
	"sync.none": {
		"Machine %s has no synced mounts: its mounts are shared. Set sync: true on a mount to keep a synchronized copy in the machine.",
		"机器 %s 没有设置同步的挂载，它的挂载都是共享方式。要在机器里保留一份同步的副本，请在挂载上设置 sync: true。",
	},
	"sync.state":    {"%s: %s", "%s：%s"},
	"sync.progress": {"Copying: %s", "正在复制：%s"},
	"sync.error":    {"Last error: %s", "最近的错误：%s"},
	"sync.conflicts": {
		"Changed on both sides, so neither was overwritten; keep the right version on one side:",
		"以下文件两边都改过，因此都没有被覆盖；请在任意一边保留正确的版本：",
	},
	"sync.problems": {"Could not be synchronized:", "以下路径无法同步："},
	"error.no-proxy-user": {
		"Machine %s has no proxy with a username, so it needs no proxy password. Set egress.proxy to a URL with a username first (cago edit %[1]s).",
		"机器 %s 没有配置带用户名的代理，因此不需要代理密码。请先把 egress.proxy 设为带用户名的地址（cago edit %[1]s）。",
	},
	"error.insufficient-memory": {
		"Machine %s needs %s of memory, but only %s is free. Stop another machine or give this one less memory (cago edit %[1]s).",
		"机器 %s 需要 %s 内存，但宿主机只剩 %s 可用。请先停止其他机器，或调小这台机器的内存（cago edit %[1]s）。",
	},
	"error.host-check": {
		"Machines cannot run on this host. %s: %s Run cago doctor for how to fix it.",
		"这台宿主机无法运行机器。%s：%s运行 cago doctor 查看修复方法。",
	},
	"error.secret-store": {
		"Cago cannot reach the host's credential store, where it keeps Secrets. %s: %s Run cago doctor for how to fix it.",
		"Cago 无法访问宿主机的凭据存储，机密保存在其中。%s：%s运行 cago doctor 查看修复方法。",
	},
	// Host Checks on Windows.
	"check.name.whpx": {"Windows Hypervisor Platform", "Windows 虚拟机监控程序平台"},
	"check.whpx/ok":   {"enabled and running", "已启用，正在运行"},
	"check.whpx/not-enabled": {
		"not enabled; QEMU needs it to run machines. Enable it, then restart Windows.",
		"没有启用，QEMU 需要它来运行机器。启用后需要重启 Windows。",
	},
	"check.whpx/no-hypervisor": {
		"enabled, but the hypervisor is not running. If you enabled it just now, restart Windows. " +
			"Otherwise the hypervisor may be turned off at boot (turn it on with bcdedit /set hypervisorlaunchtype auto, then restart), " +
			"or virtualization (Intel VT-x, AMD-V) may be off in the firmware (BIOS/UEFI) settings.",
		"已启用，但虚拟机监控程序没有运行。如果刚刚启用，请重启 Windows；" +
			"否则可能是启动时关闭了虚拟机监控程序（用 bcdedit /set hypervisorlaunchtype auto 打开后重启），或者固件（BIOS/UEFI）设置里关闭了虚拟化（Intel VT-x、AMD-V）。",
	},
	"check.whpx/unknown":    {"could not tell whether it is enabled: %s", "无法确定是否已启用：%s"},
	"check.name.cagos-qemu": {"Cago's QEMU", "Cago 自带的 QEMU"},
	"check.cagos-qemu/ok":   {"complete, in %s", "完整，位于 %s"},
	"check.cagos-qemu/missing": {
		"not found in %s. " + cagosQEMUOnlyEN,
		"在 %s 里没有找到。" + cagosQEMUOnlyZH,
	},
	"check.cagos-qemu/incomplete": {
		"%s lacks %s. " + cagosQEMUOnlyEN,
		"%s 里缺少 %s。" + cagosQEMUOnlyZH,
	},

	"error.read-only-mount": {
		"Mount %s of machine %s is read-only, but this host shares Mounts over virtiofs, whose virtiofsd can share a directory only writable, " +
			"so Cago does not start the machine. Make the Mount writable (writable: true), " +
			"or synced (sync: true) to give the machine a copy that follows the host's files: cago edit %[2]s",
		"机器 %[2]s 的挂载 %[1]s 是只读的，但这台宿主机通过 virtiofs 共享挂载，而 virtiofsd 只能以可写方式共享目录，因此 Cago 不启动这台机器。" +
			"请把挂载改为可写（writable: true），或者改为同步（sync: true），让机器里保存一份跟随宿主文件变化的副本：cago edit %[2]s",
	},
	"doctor.nothing": {"There is nothing to check on this host yet.", "这台宿主机暂时没有需要检查的项。"},
	"doctor.line":    {"%s: %s", "%s：%s"},
	"doctor.fix":     {"To fix it, run the command for your system:", "修复方法，运行与你的系统对应的命令："},
	"doctor.failed": {
		"%d check failed: machines cannot run until it is fixed.",
		"有 %d 项检查失败，修复之前无法运行机器。",
	},
	"doctor.warned":   {"No check failed; see the warnings above.", "没有检查失败，请留意上面的警告。"},
	"doctor.passed":   {"All checks passed.", "全部检查通过。"},
	"check.pass":      {"ok", "通过"},
	"check.warn":      {"WARN", "警告"},
	"check.fail":      {"FAIL", "失败"},
	"check.name.qemu": {"QEMU", "QEMU"},
	"check.qemu/ok":   {"%s %s", "%s %s"},
	"check.qemu/missing": {
		"%s is not installed.",
		"没有安装 %s。",
	},
	"check.qemu/too-old": {
		"%s %s is too old; Cago needs %s or later.",
		"%s 的版本 %s 太旧，Cago 需要 %s 或更新的版本。",
	},
	"check.qemu/unknown-version": {
		"could not tell the version of %s; Cago needs %s or later.",
		"无法确定 %s 的版本，Cago 需要 %s 或更新的版本。",
	},
	"check.name.kvm": {"KVM", "KVM"},
	"check.kvm/ok":   {"/dev/kvm is usable", "/dev/kvm 可以使用"},
	"check.kvm/no-access": {
		"you cannot open /dev/kvm. Add yourself to the kvm group, then log out and in again: a new group applies from the next login.",
		"当前用户无法打开 /dev/kvm。请把自己加入 kvm 组，然后注销并重新登录：新加入的组从下次登录起才生效。",
	},
	"check.kvm/missing": {
		"/dev/kvm does not exist. Turn on hardware virtualization (Intel VT-x or AMD-V) in the firmware settings and load KVM's module; if this host is itself a virtual machine, turn on nested virtualization.",
		"/dev/kvm 不存在。请在固件设置中开启硬件虚拟化（Intel VT-x 或 AMD-V）并加载 KVM 模块；如果这台宿主机本身是虚拟机，请开启嵌套虚拟化。",
	},
	"check.kvm/error":      {"cannot use /dev/kvm: %s", "无法使用 /dev/kvm：%s"},
	"check.name.virtiofsd": {"virtiofsd", "virtiofsd"},
	"check.virtiofsd/ok":   {"its sandbox can run", "沙箱可以运行"},
	"check.virtiofsd/apparmor": {
		"AppArmor keeps Cago's virtiofsd from starting its sandbox, so Mounts are shared over SSHFS, which is slower. sudo cago setup installs an AppArmor profile that allows it for Cago's virtiofsd alone; restart cagod after running it. (%s)",
		"AppArmor 不允许 Cago 的 virtiofsd 启动沙箱，因此挂载改用较慢的 SSHFS 共享。sudo cago setup 会安装一份 AppArmor 配置，只允许 Cago 的 virtiofsd 启动沙箱；运行后请重启 cagod。（%s）",
	},
	"check.virtiofsd/sandbox": {
		"Cago's virtiofsd cannot start its sandbox, so Mounts are shared over SSHFS, which is slower. (%s)",
		"Cago 的 virtiofsd 无法启动沙箱，因此挂载改用较慢的 SSHFS 共享。（%s）",
	},
	"check.virtiofsd/missing": {
		"Cago's virtiofsd is missing, so Mounts are shared over SSHFS, which is slower. Install Cago from a release package. (%s)",
		"缺少 Cago 的 virtiofsd，因此挂载改用较慢的 SSHFS 共享。请用发布包安装 Cago。（%s）",
	},
	"check.name.secret-service": {"Secret Service", "Secret Service"},
	"check.secret-service/ok":   {"available on the session bus", "会话总线上可用"},
	"check.secret-service/no-session-bus": {
		"cannot reach the D-Bus session bus, where the Secret Service runs. Cago keeps Secrets only there, never in plain files. " +
			"Log in to a desktop session; on a server without one, start a shell with dbus-run-session -- bash, " +
			"unlock a keyring in it with gnome-keyring-daemon --unlock --components=secrets (it reads the password from standard input), " +
			"and run cago from that shell. (%s)",
		"无法连接 D-Bus 会话总线，Secret Service 运行在它上面。Cago 只把机密保存在其中，不会退回明文文件。" +
			"请登录桌面会话；没有桌面的服务器上，先用 dbus-run-session -- bash 打开一个 shell，" +
			"在其中用 gnome-keyring-daemon --unlock --components=secrets 解锁密钥环（它从标准输入读取密码），" +
			"再从这个 shell 运行 cago。（%s）",
	},
	"check.secret-service/missing": {
		"there is no Secret Service on the D-Bus session bus. Cago keeps Secrets only there, never in plain files: install one, such as GNOME Keyring, then log in again.",
		"D-Bus 会话总线上没有 Secret Service。Cago 只把机密保存在其中，不会退回明文文件：请安装一个（例如 GNOME Keyring），然后重新登录。",
	},
	"check.name.ping": {"Ping", "Ping"},
	"check.ping/ok":   {"pings from machines can be sent without privileges", "机器里的 ping 可以不用特权从宿主发出"},
	"check.ping/not-permitted": {
		"net.ipv4.ping_group_range (%s) leaves out all your groups, so pings from machines go unanswered; everything else works. Allow every group, as systemd does by default.",
		"net.ipv4.ping_group_range（%s）不包含你所在的任何组，因此机器里的 ping 收不到回复，其他功能不受影响。请像 systemd 的默认设置那样允许所有组。",
	},
	"check.ping/unknown": {
		"cannot tell whether pings from machines can be sent: %s",
		"无法确定机器里的 ping 能否从宿主发出：%s",
	},
	"error.image-mirror": {
		"Invalid image mirror %s: use an http or https base URL, e.g. https://mirror.example/cago/",
		"镜像站地址 %s 无效：请使用 http 或 https 的基础地址，例如 https://mirror.example/cago/",
	},
	"error.storage-change": {
		"The storage is in %s; to put it elsewhere, move it instead of editing the settings.",
		"存放位置在 %s；要换到别处，请搬迁存放位置，不要直接修改设置。",
	},
	"error.language-from-env": {
		"The language is set by the environment variable CAGO_LANG.",
		"语言由环境变量 CAGO_LANG 决定。",
	},
	"error.storage-same": {"The storage is already in %s.", "存放位置已经在 %s。"},
	"error.storage-inside": {
		"%s is inside the storage's folder %s: choose a folder outside it.",
		"%s 在存放位置的文件夹 %s 里面：请选择它外面的文件夹。",
	},
	"error.storage-occupied": {
		"%s already exists: choose a folder without lima or images in it.",
		"%s 已经存在：请选择不含 lima 和 images 的文件夹。",
	},
	"error.storage-read-only": {
		"%s cannot be written to: choose another folder.",
		"无法写入 %s：请选择别的文件夹。",
	},
	"error.storage-no-space": {
		"About %s is copied, but the disk of %s has only %s free.",
		"要复制约 %s，但 %s 所在的盘只剩 %s 可用空间。",
	},
	"settings.choose-storage": {"Choose where to keep images and machine disks", "选择存放镜像和机器磁盘的位置"},
	"identity.choose-ssh-key": {"Choose an SSH private key", "选择 SSH 私钥"},
	"machines.choose-mount":   {"Choose a folder to mount", "选择要挂载的文件夹"},
	"error.note-not-saved": {
		"The snapshot %s was taken, but cagod is from an older Cago and did not keep its note.",
		"已创建快照 %s，但 cagod 来自旧版 Cago，没有保存备注。",
	},
	"error.machine-renamed": {
		"This is the configuration of %s: its name cannot change here",
		"这是 %s 的配置：不能在这里改名称",
	},
	"error.config-changed": {
		"%s was changed elsewhere after you opened it. Reload it and make your changes again.",
		"%s 在你打开之后被别处修改过。请重新加载，再改一次。",
	},
	"error.settings-changed": {
		"The settings were changed elsewhere after you opened them. Reload them and make your changes again.",
		"设置在你打开之后被别处修改过。请重新加载，再改一次。",
	},
	"error.invalid-config": {"Invalid configuration: %s", "配置无效：%s"},
	"error.at":             {"%s: %s", "%s：%s"},

	// Reason codes of invalid configurations and values (internal/i18n/reason).
	"name.kind.machine":                 {"machine", "机器"},
	"name.kind.identity":                {"identity", "身份"},
	"name.kind.snapshot":                {"snapshot", "快照"},
	"error.name/empty":                  {"The %[1]s name cannot be empty.", "%[1]s名称不能为空。"},
	"error.name/invalid-char":           {"Invalid %s name \"%s\": use only letters, digits and '-'.", "%s名称“%s”无效：只能使用字母、数字和“-”。"},
	"error.name/must-start-with-letter": {"Invalid %s name \"%s\": it must start with a letter.", "%s名称“%s”无效：必须以字母开头。"},
	"error.name/ends-with-hyphen":       {"Invalid %s name \"%s\": it cannot end with '-'.", "%s名称“%s”无效：不能以“-”结尾。"},
	"error.name/too-long":               {"Invalid %s name \"%s\": use at most 32 characters.", "%s名称“%s”无效：最多 32 个字符。"},
	"error.tool-name": {
		"Invalid tool name \"%s\": use lowercase letters, digits and '-', starting with a letter.",
		"工具名称“%s”无效：只能使用小写字母、数字和“-”，并以字母开头。",
	},
	"error.template-name": {
		"Invalid template name \"%s\": use lowercase letters, digits and '-', starting with a letter.",
		"模板名称“%s”无效：只能使用小写字母、数字和“-”，并以字母开头。",
	},
	"error.unknown-identity": {"Identity %s does not exist.", "身份 %s 不存在。"},
	"error.yaml-exclusive":   {"With the whole configuration given as YAML, %s must be empty.", "给出完整的 YAML 配置时，%s 必须为空。"},
	"error.config-syntax":    {"The YAML is not valid: %s", "YAML 格式有误：%s"},
	"error.config-api-version": {
		"Unsupported apiVersion \"%s\": this version of Cago reads cago/v1.",
		"不支持的 apiVersion“%s”：这个版本的 Cago 读取 cago/v1。",
	},
	"error.config-kind": {"This file is of kind \"%s\", not %s.", "这个文件的 kind 是“%s”，不是 %s。"},
	"error.env-name": {
		"Invalid environment variable name \"%s\": use letters, digits and '_', not starting with a digit.",
		"环境变量名“%s”无效：只能使用字母、数字和“_”，且不能以数字开头。",
	},
	"error.env-conflict":       {"%s is both an environment variable and a secret; keep only one.", "%s 同时是环境变量和机密，只能保留一种。"},
	"error.proxy/empty":        {"The proxy address is empty.", "代理地址为空。"},
	"error.proxy/malformed":    {"The proxy address is not a valid URL.", "代理地址不是有效的 URL。"},
	"error.proxy/missing-host": {"The proxy address has no host.", "代理地址缺少主机名。"},
	"error.proxy/invalid-host": {"The proxy's host is not valid.", "代理地址的主机名无效。"},
	"error.proxy/missing-port": {"The proxy address needs a port, e.g. http://proxy.example:8080.", "代理地址需要端口，例如 http://proxy.example:8080。"},
	"error.proxy/invalid-port": {"The proxy's port must be 1-65535.", "代理端口必须在 1～65535 之间。"},
	"error.proxy/unsupported-scheme": {
		"The proxy address must start with http://, https://, socks5:// or socks5h://.",
		"代理地址必须以 http://、https://、socks5:// 或 socks5h:// 开头。",
	},
	"error.proxy/unexpected-path": {
		"The proxy address must not have a path, query or fragment.",
		"代理地址不能带路径、查询参数或片段。",
	},
	"error.proxy/password-in-file": {
		"Do not write the proxy password in the configuration: store it as a secret, with cago secret set --proxy.",
		"不要把代理密码写在配置里：请用 cago secret set --proxy 把它保存为机密。",
	},
	"error.egress/unknown-mode": {"Unknown egress mode \"%s\": use direct, proxy or offline.", "未知的出口模式“%s”：可选 direct、proxy 或 offline。"},
	"error.egress/proxy-not-allowed": {
		"A proxy is set only with egress mode proxy, not %s.",
		"只有出口模式为 proxy 时才能设置代理，当前是 %s。",
	},
	"error.egress/proxy-required": {"Egress mode proxy needs a proxy address.", "出口模式为 proxy 时必须填写代理地址。"},
	"error.guest-path/empty":      {"The path in the machine is empty.", "机器里的路径为空。"},
	"error.guest-path/not-absolute": {
		"The path in the machine \"%s\" must be absolute: start it with / or ~.",
		"机器里的路径“%s”必须是绝对路径：以 / 或 ~ 开头。",
	},
	"error.guest-path/unsupported-tilde": {
		"\"%s\": of the paths starting with ~, only ~ and ~/... are supported, the home directory of the machine's user.",
		"“%s”：以 ~ 开头的路径只支持 ~ 和 ~/...，即机器默认用户的主目录。",
	},
	"error.guest-path/root": {"\"%s\" is the machine's root directory and cannot be used here.", "“%s”是机器的根目录，不能用在这里。"},
	"error.host-path/empty": {"The host path is empty.", "宿主路径为空。"},
	"error.host-path/not-absolute": {
		"The host path \"%s\" must be absolute, e.g. D:/code/app or /home/me/app.",
		"宿主路径“%s”必须是绝对路径，例如 D:/code/app 或 /home/me/app。",
	},
	"error.host-path/unsupported": {
		"The host path \"%s\" is not supported yet (network shares are not).",
		"暂不支持宿主路径“%s”（例如网络共享）。",
	},
	"error.mount/duplicate": {"Two mounts have the same target %s.", "有两个挂载的目标都是 %s。"},
	"error.mount/overlapping": {
		"The mounts at %s and %s are nested, but with different host directories or access; nested mounts must agree.",
		"挂载 %s 和 %s 互相嵌套，但宿主目录或访问方式不一致；嵌套的挂载必须一致。",
	},
	"error.mount/overlapping-identity": {
		"The mount at %s and the mount at %s of identity %s are nested, but with different host directories or access; nested mounts must agree.",
		"挂载 %[1]s 和身份 %[3]s 的挂载 %[2]s 互相嵌套，但宿主目录或访问方式不一致；嵌套的挂载必须一致。",
	},
	"error.sync-mount": {
		"The mount at %s cannot sync: it covers the home directory, which starting a sync would empty. Sync a directory inside it instead.",
		"挂载 %s 不能同步：它覆盖了主目录，开始同步会清空机器里的这部分内容。请改为同步其中的子目录。",
	},
	"error.sync-mount-identity": {
		"The mount at %s of identity %s cannot sync: it covers the home directory, which starting a sync would empty. Sync a directory inside it instead.",
		"身份 %[2]s 的挂载 %[1]s 不能同步：它覆盖了主目录，开始同步会清空机器里的这部分内容。请改为同步其中的子目录。",
	},
	"error.locale/language": {
		"Invalid language \"%s\": use a name such as zh_CN.UTF-8 or en_US.",
		"语言“%s”无效：请使用 zh_CN.UTF-8、en_US 这样的名称。",
	},
	"error.locale/timezone": {"Invalid time zone \"%s\": use a name such as Asia/Shanghai.", "时区“%s”无效：请使用 Asia/Shanghai 这样的名称。"},
	"error.size": {
		"Invalid size \"%s\": use a whole number with MiB, GiB or TiB, e.g. 8GiB.",
		"大小“%s”无效：请用整数加 MiB、GiB 或 TiB，例如 8GiB。",
	},
	"error.port":                  {"Invalid port %s: use 1-65535.", "端口 %s 无效：必须在 1～65535 之间。"},
	"error.port-forward-conflict": {"Host port %s is used by more than one port forward.", "宿主端口 %s 被多个端口转发使用。"},
	"error.resources/cpus":        {"At least %s CPU is needed.", "CPU 至少需要 %s 个。"},
	"error.resources/memory":      {"At least %s of memory is needed.", "内存至少需要 %s。"},
	"error.resources/disk":        {"At least %s of disk is needed.", "磁盘至少需要 %s。"},
	"error.resources/disk-shrink": {"The disk can only grow: it is %s, so it cannot become %s.", "磁盘只能扩大：当前是 %s，不能改为 %s。"},
	"error.tool-duplicate":        {"Tool %s is chosen twice.", "工具 %s 被选择了两次。"},
	"error.tool-entry": {
		"Write a tool as name, name: version, or name: {version: x, update: true}.",
		"工具的写法是 name、name: version 或 name: {version: x, update: true}。",
	},
	"error.idle-stop": {
		"Invalid idle stop \"%s\": use a duration such as 30m or 2h.",
		"空闲停止时间“%s”无效：请使用 30m、2h 这样的时长。",
	},
	"error.unknown-tool":      {"There is no tool %s.", "没有名为 %s 的工具。"},
	"error.tool-version":      {"Tool %s has no version %s; choose from: %s", "工具 %s 没有版本 %s，可选：%s"},
	"error.tool-version-none": {"Tool %s has no versions to choose from.", "工具 %s 没有可选的版本。"},
	"error.tool-update":       {"Tool %s has no update to run at start.", "工具 %s 没有可在启动时执行的更新。"},
	"error.tool-definition":   {"Invalid definition of tool %s: %s", "工具 %s 的定义无效：%s"},
	"error.image":             {"Unknown image \"%s\": use golden or minimal.", "未知的镜像“%s”：可选 golden 或 minimal。"},
	"error.control-char":      {"Write it on one line, without tabs or invisible characters.", "请写成一行，不要包含换行、制表符或不可见字符。"},
	"error.description":       {"Write a description as one text, or as {en: ..., zh: ...} with en required.", "说明写成一段文字，或写成 {en: ..., zh: ...}（en 必填）。"},
	"error.ssh-exclusive":     {"Use either ssh.keys or ssh.hostAgent, not both.", "ssh.keys 和 ssh.hostAgent 只能二选一。"},
	"error.generic":           {"Error: %s", "错误：%s"},

	// The fixes after the M2 review.
	"error.cagod-too-old-ui": {
		"This cagod is too old for this: it is from an older Cago. To restart cagod, stop the process whose ID is in %s, then open the UI again.",
		"cagod 版本过旧，不支持这项操作。要重启 cagod，请结束进程号记录在 %s 中的进程，再重新打开界面。",
	},
	"error.snapshot-name-shared": {
		"Machine %s has %s snapshots named %s (QEMU IDs %s), so which one is meant is unclear. Delete all but one with qemu-img snapshot -d.",
		"机器 %s 有 %s 个名为 %s 的快照（QEMU ID 为 %s），无法确定要操作哪一个。请用 qemu-img snapshot -d 删掉多余的，只留一个。",
	},
}
