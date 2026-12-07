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
	"status.not-created":  {"not created", "未创建"},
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
	"snapshots.header":  {"NAME\tCREATED", "名称\t创建时间"},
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
	"snapshot.deleted":  {"Deleted snapshot %s.", "已删除快照 %s。"},
	"version":           {"cago %s (lima %s)", "cago %s（lima %s）"},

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
	"name.empty":                  {"Enter a name.", "请输入名称。"},
	"name.invalid-char":           {"Use only letters, digits and '-'.", "只能使用字母、数字和“-”。"},
	"name.must-start-with-letter": {"The name must start with a letter.", "名称必须以字母开头。"},
	"name.ends-with-hyphen":       {"The name cannot end with '-'.", "名称不能以“-”结尾。"},
	"name.too-long":               {"Use at most 32 characters.", "最多 32 个字符。"},
	"error.machine-state":         {"Machine %s is %s; this needs a stopped machine.", "机器 %s 当前%s，此操作需要先停止机器。"},
	"error.missing-secret":        {"Secret %s of %s %s has no value. Set it with: cago secret set", "%[2]s %[3]s 的机密 %[1]s 还没有值，请用 cago secret set 设置"},
	"error.identity-in-use":       {"Identity %s is still used by: %s", "身份 %s 仍被这些机器使用：%s"},
	"error.machines-running":      {"Stop these machines first: %s", "请先停止这些机器：%s"},
	"setup.none":                  {"This host needs no setup.", "这台宿主机不需要额外设置。"},
	"setup.done":                  {"Set up: %s", "已设置：%s"},
	"storage.moved": {
		"Moved the images and machine disks to %s.",
		"已把镜像和机器磁盘搬到 %s。",
	},
	"error.not-running": {"Machine %s is not running. Start it with: cago start %[1]s", "机器 %s 没有在运行。请用 cago start %[1]s 启动。"},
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
	"settings.choose-storage": {"Choose where to keep images and machine disks", "选择存放镜像和机器磁盘的位置"},
	"identity.choose-ssh-key": {"Choose an SSH private key", "选择 SSH 私钥"},
	"machines.choose-mount":   {"Choose a folder to mount", "选择要挂载的文件夹"},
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
	"error.generic":        {"Error: %s", "错误：%s"},
}
