// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package i18n

// helpCatalog is the CLI's help (`cago ... --help`): "cli." and a command's
// path is its description, with ".long" and ".example" its long description
// and example, with ".flag.<name>" its flags' descriptions; "cli.flag.<name>"
// describes a flag the same for every command, and "usage.*" are the
// headings of the usage. cobra's own help and completion commands are here
// too. The metasyntax (NAME, MACHINE, [command], [flags]) stays as written.
var helpCatalog = map[string]message{
	"usage.usage":        {"Usage:", "用法："},
	"usage.aliases":      {"Aliases:", "别名："},
	"usage.examples":     {"Examples:", "示例："},
	"usage.commands":     {"Available Commands:", "可用命令："},
	"usage.flags":        {"Flags:", "选项："},
	"usage.global-flags": {"Global Flags:", "全局选项："},
	"usage.topics":       {"Additional help topics:", "其他帮助主题："},
	"usage.more":         {`Use "%s [command] --help" for more information about a command.`, `用 "%s [command] --help" 查看命令的详细说明。`},

	"cli.flag.help":            {"help for %s", "查看 %s 的帮助"},
	"cli.flag.no-descriptions": {"disable completion descriptions", "补全时不显示说明"},

	"cli": {"Isolated Linux machines for AI coding tools", "给 AI 编程工具用的隔离 Linux 机器"},
	"cli.long": {
		"Isolated Linux machines for AI coding tools.\n\ncago <machine> [command...] runs a command in a machine; cago <machine> opens a shell.",
		"给 AI 编程工具用的隔离 Linux 机器。\n\ncago <机器> [命令...] 在机器里运行命令；cago <机器> 打开一个 shell。",
	},

	"cli.create":                   {"Create a machine (its VM is created on first start)", "创建机器（虚拟机在第一次启动时创建）"},
	"cli.create.flag.template":     {"template to create the machine from", "创建机器所用的模板"},
	"cli.create.flag.identity":     {"identity to bind", "要绑定的身份"},
	"cli.create.flag.display-name": {"name shown in the UI", "在界面里显示的名称"},
	"cli.ls":                       {"List machines", "列出机器"},
	"cli.start":                    {"Start a machine", "启动机器"},
	"cli.stop":                     {"Stop a machine", "停止机器"},
	"cli.ports": {
		"List a running machine's port forwards: where each listens on the host",
		"列出运行中机器的端口转发：每条在宿主上监听的地址",
	},
	"cli.sync": {
		"Show the sync of a running machine's synced mounts: their state and any conflicts",
		"查看运行中机器的同步挂载：同步的状态和冲突",
	},
	"cli.storage":      {"Manage where the images and machine disks are kept", "管理镜像和机器磁盘的存放位置"},
	"cli.storage.move": {"Move the images and machine disks to DIR (all machines must be stopped)", "把镜像和机器磁盘搬到 DIR（所有机器都必须已停止）"},
	"cli.settings":     {"Show or edit Cago's global settings (image mirrors, storage)", "查看或修改 Cago 的全局设置（镜像站、存放位置）"},
	"cli.settings.show": {
		"Show the settings, and where the images and machine disks are kept",
		"查看全局设置，以及镜像和机器磁盘的存放位置",
	},
	"cli.settings.edit": {"Edit the settings in your editor", "用编辑器修改全局设置"},
	"cli.setup":         {"Set the host up for Cago, once, as an administrator (sudo cago setup)", "以管理员身份为 Cago 设置宿主机，只需一次（sudo cago setup）"},
	"cli.rm":            {"Delete a machine, its VM and its secrets", "删除机器、它的虚拟机和机密"},
	"cli.edit": {
		"Edit a machine's (or, with --identity, an identity's) configuration in your editor",
		"用编辑器修改机器的配置（加 --identity 时是身份的配置）",
	},
	"cli.edit.flag.identity": {"edit an identity instead of a machine", "修改身份而不是机器"},
	"cli.run": {
		"Run a command in a machine (the unambiguous form of `cago MACHINE COMMAND`)",
		"在机器里运行命令（`cago MACHINE COMMAND` 不会有歧义的写法）",
	},
	"cli.shell":                     {"Open a shell in a machine", "在机器里打开 shell"},
	"cli.snapshot":                  {"Manage snapshots of a stopped machine", "管理已停止机器的快照"},
	"cli.snapshot.ls":               {"List a machine's snapshots, with their notes", "列出机器的快照和备注"},
	"cli.snapshot.create":           {"Take a snapshot of a stopped machine's disk, optionally with a note", "给已停止机器的磁盘拍快照，可以附一条备注"},
	"cli.snapshot.create.flag.note": {"a note about the snapshot, on one line", "快照的备注，只能一行"},
	"cli.snapshot.restore": {
		"Roll a stopped machine's disk back to a snapshot (what changed since is lost; mounted host directories are not)",
		"把已停止机器的磁盘恢复到快照（之后的改动会丢失；挂载的宿主目录不受影响）",
	},
	"cli.snapshot.rm": {"Delete a snapshot of a stopped machine", "删除已停止机器的快照"},
	"cli.identity": {
		"Manage identities (accounts, keys and configuration brought into machines)",
		"管理身份（带进机器的账号、密钥和配置）",
	},
	"cli.identity.ls":          {"List identities", "列出身份"},
	"cli.identity.create":      {"Create an identity", "创建身份"},
	"cli.identity.rm":          {"Delete an unused identity and its secrets", "删除没有机器使用的身份和它的机密"},
	"cli.secret":               {"Manage secrets kept in the host credential store", "管理保存在宿主凭据存储里的机密"},
	"cli.secret.flag.identity": {"the owner is an identity, not a machine", "所有者是身份，不是机器"},
	"cli.secret.flag.proxy": {
		"the password of the machine's proxy (kept on the host only, never given to the machine)",
		"机器代理的密码（只保存在宿主上，不交给机器）",
	},
	"cli.secret.set": {
		"Set a secret of a machine (or, with --identity, an identity; with --proxy, a machine's proxy password); the value is read from the terminal or stdin",
		"设置机器的机密（加 --identity 时是身份的机密；加 --proxy 时是机器代理的密码）；值从终端或标准输入读取",
	},
	"cli.secret.rm": {
		"Delete a secret of a machine (or, with --identity, an identity; with --proxy, a machine's proxy password)",
		"删除机器的机密（加 --identity 时是身份的机密；加 --proxy 时是机器代理的密码）",
	},
	"cli.template":    {"List templates", "查看模板"},
	"cli.template.ls": {"List the built-in and your own templates", "列出内置模板和你自己的模板"},
	"cli.tool":        {"List the tools machines can install", "查看机器可以安装的工具"},
	"cli.tool.ls":     {"List the tools machines can install", "列出机器可以安装的工具"},
	"cli.doctor":      {"Check that this host can run machines, and how to fix what it lacks", "检查这台宿主机能否运行机器，以及缺什么、怎么补"},
	"cli.version":     {"Show the versions of cago and lima", "显示 cago 和 lima 的版本"},

	// cobra's own commands.
	"cli.help": {"Help about any command", "查看任意命令的帮助"},
	"cli.help.long": {
		"Help provides help for any command in the application.\nSimply type cago help [path to command] for full details.",
		"显示任意命令的帮助。\n输入 cago help [命令路径] 查看详细说明。",
	},
	"cli.completion": {"Generate the autocompletion script for the specified shell", "生成指定 shell 的自动补全脚本"},
	"cli.completion.long": {
		"Generate the autocompletion script for cago for the specified shell.\nSee each sub-command's help for details on how to use the generated script.\n",
		"为指定的 shell 生成 cago 的自动补全脚本。\n各子命令的帮助说明了怎样使用生成的脚本。\n",
	},
	"cli.completion.bash": {"Generate the autocompletion script for bash", "生成 bash 的自动补全脚本"},
	"cli.completion.bash.long": {
		`Generate the autocompletion script for the bash shell.

This script depends on the 'bash-completion' package.
If it is not installed already, you can install it via your OS's package manager.

To load completions in your current shell session:

	source <(cago completion bash)

To load completions for every new session, execute once:

#### Linux:

	cago completion bash > /etc/bash_completion.d/cago

#### macOS:

	cago completion bash > $(brew --prefix)/etc/bash_completion.d/cago

You will need to start a new shell for this setup to take effect.
`,
		`生成 bash 的自动补全脚本。

这个脚本依赖 bash-completion 软件包。
如果还没有安装，可以用系统的包管理器安装。

在当前的 shell 会话里加载补全：

	source <(cago completion bash)

要让以后每个新会话都加载补全，执行一次：

#### Linux：

	cago completion bash > /etc/bash_completion.d/cago

#### macOS：

	cago completion bash > $(brew --prefix)/etc/bash_completion.d/cago

新开一个 shell 后生效。
`,
	},
	"cli.completion.zsh": {"Generate the autocompletion script for zsh", "生成 zsh 的自动补全脚本"},
	"cli.completion.zsh.long": {
		`Generate the autocompletion script for the zsh shell.

If shell completion is not already enabled in your environment you will need
to enable it.  You can execute the following once:

	echo "autoload -U compinit; compinit" >> ~/.zshrc

To load completions in your current shell session:

	source <(cago completion zsh)

To load completions for every new session, execute once:

#### Linux:

	cago completion zsh > "${fpath[1]}/_cago"

#### macOS:

	cago completion zsh > $(brew --prefix)/share/zsh/site-functions/_cago

You will need to start a new shell for this setup to take effect.
`,
		`生成 zsh 的自动补全脚本。

如果你的环境还没有启用 shell 补全，需要先启用。可以执行一次：

	echo "autoload -U compinit; compinit" >> ~/.zshrc

在当前的 shell 会话里加载补全：

	source <(cago completion zsh)

要让以后每个新会话都加载补全，执行一次：

#### Linux：

	cago completion zsh > "${fpath[1]}/_cago"

#### macOS：

	cago completion zsh > $(brew --prefix)/share/zsh/site-functions/_cago

新开一个 shell 后生效。
`,
	},
	"cli.completion.fish": {"Generate the autocompletion script for fish", "生成 fish 的自动补全脚本"},
	"cli.completion.fish.long": {
		`Generate the autocompletion script for the fish shell.

To load completions in your current shell session:

	cago completion fish | source

To load completions for every new session, execute once:

	cago completion fish > ~/.config/fish/completions/cago.fish

You will need to start a new shell for this setup to take effect.
`,
		`生成 fish 的自动补全脚本。

在当前的 shell 会话里加载补全：

	cago completion fish | source

要让以后每个新会话都加载补全，执行一次：

	cago completion fish > ~/.config/fish/completions/cago.fish

新开一个 shell 后生效。
`,
	},
	"cli.completion.powershell": {"Generate the autocompletion script for powershell", "生成 PowerShell 的自动补全脚本"},
	"cli.completion.powershell.long": {
		`Generate the autocompletion script for powershell.

To load completions in your current shell session:

	cago completion powershell | Out-String | Invoke-Expression

To load completions for every new session, add the output of the above command
to your powershell profile.
`,
		`生成 PowerShell 的自动补全脚本。

在当前的 shell 会话里加载补全：

	cago completion powershell | Out-String | Invoke-Expression

要让以后每个新会话都加载补全，把上面命令的输出加到你的 PowerShell 配置文件（profile）里。
`,
	},
}

func init() {
	for key, m := range helpCatalog {
		if _, taken := catalog[key]; taken {
			panic("i18n: " + key + " is in both catalogs")
		}
		catalog[key] = m
	}
}
