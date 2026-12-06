# Cago 架构

本文描述 Cago 的整体结构、分层与依赖规则、目录划分以及核心行为约定。术语以 [GLOSSARY.md](../GLOSSARY.md) 为准，每项重要决策的背景见 [docs/adr/](./adr/)。

## 1. 进程模型

```
┌─ 桌面 UI（Tauri）─┐   ┌─ cago CLI ─┐
└────────┬─────────┘   └─────┬──────┘
         └── 本地 gRPC API（Windows：命名管道；macOS/Linux：Unix socket）──┐
                                                                         ▼
                         cagod（常驻服务，随用户登录启动）
                         ├─ Machine / Identity / Template / Agent 的管理
                         ├─ Image 的下载、校验与缓存
                         ├─ Secret 的读写（系统凭据存储）
                         └─ 为每台运行中的 Machine 拉起一个 Supervisor ──┐
                                                                         ▼
                         cago-supervisor（每台 Machine 一个）
                         ├─ 虚拟机进程（QEMU+WHPX / Virtualization.framework / QEMU+KVM）
                         ├─ 用户态网络与 Egress 强制执行
                         ├─ Mount、Port Forward、ssh-agent 转发
                         └─ 与 Machine 内 guest agent 的控制通道
                                                                         ▼
                         Machine（Debian 13 黄金镜像 + Lima guest agent）
```

- Machine 的生命周期独立于 UI 和 CLI：关闭 UI 后，Machine 照常运行（ADR-0004）。
- `cagod` 是唯一的状态持有者，CLI 与 UI 都不直接读写数据目录。
- Supervisor 基于 Lima 的 hostagent 实现，Lima 的 `StartWithPaths` 允许由调用方指定其可执行文件路径。

## 2. 分层与依赖规则

```
入口层     cmd/*、internal/cli、internal/server、ui/
   ↓
应用层     internal/app          用例编排；在这里定义它所需的接口
   ↓
领域层     internal/domain       纯模型、校验、默认值；不做 IO
   ↑ 按接口反向依赖
适配层     internal/runtime/lima、internal/images、internal/store、internal/platform ……
```

依赖规则由 golangci-lint 的 `depguard` 在 CI 中强制检查：

| 包 | 允许依赖 |
|---|---|
| `internal/domain` | 只用标准库 |
| `internal/app` | `domain`，以及自己定义的接口 |
| `internal/runtime/lima`、`internal/supervisor` | `domain`、Lima |
| `internal/server` | `app`、`api` |
| `internal/cli` | `client`、`api` |
| 其他所有包 | **禁止 import Lima**（`github.com/lima-vm/lima/...`） |

其他约定：
- **Lima 的类型不得越过适配层**：`limatype.Instance` 等类型不能出现在 `app`、`api` 或 UI 中。
- **平台差异集中处理**：路径、IPC、系统服务注册、凭据存储等放在 `internal/platform`，用 build tag 区分；业务代码中不出现 `runtime.GOOS` 判断。
- **接口定义在使用方**：只有真的存在第二种实现（包括测试用的假实现）时，才为它定义接口。
- **不建 `pkg/`、`utils/`、`common/`**：所有代码放在 `internal/`；工具函数跟随使用它的包。
- **单一 Go 模块**：根目录一个 `go.mod`，`replace github.com/lima-vm/lima/v2 => ./third_party/lima`。
- **可测试性是分层的目的之一**：领域层是纯函数，应用层通过 Fake 测试，因此默认测试不需要任何真实环境。测试约定见 [TESTING.md](./TESTING.md)（ADR-0012）。

## 3. 目录结构

```
Cago/
├─ api/cago/v1/            gRPC/proto 定义（对外契约）；生成的代码放在 api/gen/
├─ cmd/                    只放 main：组装依赖，然后交给 internal
│  ├─ cago/                CLI
│  ├─ cagod/               常驻服务
│  └─ cago-supervisor/     每台 Machine 一个的宿主侧进程
├─ internal/
│  ├─ domain/              Machine、Identity、Template、Agent、Mount、Egress …… 的模型与校验
│  ├─ app/                 用例：创建/启动/停止/执行命令/快照 ……
│  ├─ config/              YAML 的解析、apiVersion 迁移、JSON Schema 生成
│  ├─ runtime/
│  │  ├─ lima/             ★ Lima 适配层：domain → lima.yaml，以及生命周期操作
│  │  └─ fake/             测试用的假运行时
│  ├─ supervisor/          ★ 基于 Lima hostagent 的 Supervisor 实现与 Cago 扩展
│  ├─ egress/              Egress 强制执行（基于 gvisor-tap-vsock，可插拔代理协议）
│  ├─ images/              Image 的多源下载、校验、缓存
│  ├─ secrets/             Secret 的存取，ssh-agent 转发
│  ├─ agents/              内置 Agent 目录，以及与用户定义的合并
│  ├─ store/               配置文件与运行时状态的持久化
│  ├─ server/              gRPC 服务实现（薄层：API ↔ app）
│  ├─ client/              gRPC 客户端
│  ├─ cli/                 CLI 命令定义（薄层：只调用 client）
│  ├─ i18n/                中英文文案
│  └─ platform/            平台差异（build tag）
├─ ui/                     Tauri 应用：src/（前端）、src-tauri/（很薄的 Rust 外壳）
├─ images/debian13/        黄金镜像的 provision 脚本与构建配置
├─ third_party/lima/       Lima subtree；CAGO_PATCHES.md 记录每一处改动
├─ test/e2e/               端到端测试
├─ docs/                   ARCHITECTURE.md、TESTING.md、adr/
├─ hack/                   开发脚本：代码生成、lint、发布
├─ GLOSSARY.md
├─ .golangci.yml
└─ go.mod
```

## 4. 与 Lima 的关系

- Lima 以 `git subtree --squash` 并入 `third_party/lima`，不改模块路径（ADR-0001）。
- 同步上游：`git subtree pull --prefix=third_party/lima https://github.com/lima-vm/lima master --squash`，大约每月一次。
- 对 Lima 的改动要小而集中，代码中以 "(Cago)" 标注，并逐条记录在本节；通用的改进优先提交给上游。
- Lima 仓库含有 git 子模块（`hack/bats/lib/*`，Lima 自身集成测试用的 bats 库）。subtree 会带入这些子模块指针，因此 Cago 根目录的 `.gitmodules` 为它们登记了路径；Cago 不需要初始化这些子模块。Lima 新增子模块时，要同步更新 `.gitmodules`，否则 CI 的检出会失败。
- **已知上游问题**：`limayaml.Unmarshal` 不能并发调用（内部的 `yqutil.ValidateContent` 每次都会替换一个全局日志后端）。适配层调用它时必须加锁；这个问题适合提交给 Lima 上游修复。
- **hostagent 的生命周期**：Lima 用 `exec.CommandContext(ctx)` 启动 hostagent，ctx 结束时会杀掉它。`limactl` 里 ctx 与命令同生命周期；cagod 里 ctx 是一次请求的，因此适配层传入 `context.WithoutCancel(ctx)`，Machine 的生命周期不随请求结束。
- **日志文件句柄**（Cago 对 Lima 的改动，`pkg/instance/start.go`）：上游启动 hostagent 后不关闭父进程一侧的日志文件句柄，`limactl` 很快退出所以无碍；cagod 常驻，在 Windows 上会导致实例目录无法删除。改为启动后立即关闭。
- **QEMU 11.1 与 Windows 11 22H2 的 WHPX**（Cago 对 Lima 的改动，`pkg/driver/qemu/whpx*.go`）：部分 22H2（build 22621）主机的 WHPX 在处理器特性中报告支持嵌套虚拟化（`NestedVirtSupport=1`），却不认识对应的分区属性（读、写都返回 `WHV_E_UNKNOWN_PROPERTY`）。QEMU 11.0.50 起据此开启嵌套虚拟化并在失败时退出（[QEMU #4383](https://gitlab.com/qemu-project/qemu/-/work_items/4383)）。驱动启动前探测一次 WHPX，仅在这种主机上改用 `-accel whpx,kernel-irqchip=off`（中断控制器改由 QEMU 模拟，I/O 密集时有性能损失）。日后附带打过上游补丁的 QEMU 时，应识别该构建并保持 `kernel-irqchip` 开启。
- Lima 在 Windows 上不会自动跟随宿主时区（`hostTimeZone()` 返回空），因此"时区跟随宿主"由 Cago 的平台层解析为具体的 IANA 时区名后，再交给翻译层。
- Cago 使用自己的数据目录作为 `LIMA_HOME`，与用户自行安装的 Lima 互不干扰。Lima 的下载缓存也通过 `LIMA_CACHE_HOME`（Cago 对 Lima 的改动）放在数据目录的 `images/` 下，因此设置 `CAGO_HOME` 就能把镜像、虚拟机磁盘和日志一起放到别的盘。
- 用户只接触 Cago 的配置格式；`internal/runtime/lima` 负责把它翻译成 `lima.yaml`。
- **Machine 的网络**（ADR-0003，`internal/egress`）：QEMU 不再使用自带的 slirp。`cago-supervisor` 在 Lima 启动 QEMU 之前，在实例目录的 `net.sock` 上提供 Cago 的用户态网络栈（gVisor netstack，交换机、DHCP、DNS 复用 gvisor-tap-vsock 的公开包），并通过环境变量 `CAGO_NETSTACK_SOCKET` 让 QEMU 驱动以 `-netdev stream` 接入（Cago 对 Lima 的改动，`pkg/driver/qemu/cago_netstack.go`）。地址与 slirp 相同（网段 `192.168.5.0/24`，网关即宿主 `.2`，DNS `.2`/`.3`，Machine `.15`），Lima 的启动脚本无需改动。Machine 发起的每个 TCP 连接都由一个 Dialer 建立，这是 Egress 强制执行的位置；SSH 端口也由该网络栈从宿主转入。
- **Egress 的强制执行**：cagod 每次启动 Machine 前在实例目录写入 `egress.json`（模式与不含密码的代理地址），`cago-supervisor` 据此构造 Dialer；代理密码是来源为 `proxy` 的 Secret，supervisor 直接从系统凭据存储读取（它继承 cagod 的环境，因此算得出同一个 Installation 命名空间），从不写入文件或环境变量，也不注入 Machine。用户以 `cago secret set --proxy MACHINE` 设置它（仅当该 Machine 的代理地址带用户名时允许），删除 Machine 时一并删除。

  | | Direct | Proxy | Offline |
  |---|---|---|---|
  | TCP（宿主以外） | 直连 | 经代理（HTTP CONNECT、HTTPS、SOCKS5），代理不可用即失败 | 拒绝 |
  | DNS | 宿主解析 | A 记录返回 `198.18.0.0/15` 中的替身地址，连接时换回域名交给代理解析；AAAA 无应答；其余拒绝 | 全部拒绝 |
  | UDP、ICMP | 转发 | 丢弃（代理无法承载） | 丢弃 |
  | 网关（宿主） | Host Access：只放行配置的宿主端口（TCP、UDP），直连宿主 `127.0.0.1`，不经代理；默认一个都不放行 | 同左 | 同左 |
- **guest agent 通道**（[#1](https://github.com/kakala666/Cago/issues/1)，`internal/guestagent`，Cago 对 Lima 的改动在 `pkg/driver/qemu/cago_guestagent.go`）：QEMU 的 Windows 版没有 vsock，上游在 Windows 上改用 virtio-serial，并注明它不完全可靠（lima-vm/lima#2064）；Linux 上则由 ssh 命令把 guest agent 的 Unix socket 转发到宿主，而 Windows 的 ssh 做不到。Cago 在两种宿主上都改为：`cago-supervisor` 经自己的网络栈在进程内直连 Machine 的 sshd（`Network.DialGuest`，宿主和 Machine 内都不多开端口），用 Lima 的密钥登录后，以 SSH 的 Unix socket 转发连到 `/run/lima-guestagent.sock`；所有连接共用一条 SSH 连接，断开（如 Machine 重启）后自动重连。guest agent 不再配置串口。端口转发的数据默认也经由这条通道（Lima 的 gRPC 隧道）；Machine 上网不经过它。
- **停止 Machine 一定会结束**：上游的平滑停止曾在 Windows 上越过自身期限一直阻塞（等待跟踪日志文件的协程退出），并因此一直持有 Machine 的锁。Cago 对 Lima 的改动（`pkg/hostagent/events`）不再等待该协程；适配层另给平滑停止设 7 分钟上限，超时或失败即强制停止。
- **cidata.iso 的临时目录**（Cago 对 Lima 的改动，`pkg/iso9660util`）：上游每次生成 cidata.iso 都在临时目录留下一个与 ISO 同大小（约 30 MB）的工作目录，每启动一次就堆积一个；改为生成后删除。
- **CI 覆盖**：Lima 是独立的 Go 模块，`go test ./...` 不包含它；CI 的单元测试另外运行被 Cago 改动过的 Lima 包（代码中以 "(Cago)" 标注），新增改动时要把包加入 `.github/workflows/ci.yml` 的列表。
- **端口转发**（Cago 对 Lima 的改动在 `pkg/portfwd`）：
  - Machine 中新出现的 TCP 监听端口会自动转发到宿主 `127.0.0.1` 的同号端口；若该端口已被宿主程序或另一台 Machine 占用，改用一个空闲端口，并在事件中报告实际地址。用户明确配置的 Port Forward 不会被改端口，占用时直接报告失败。
  - `cago ports MACHINE` 列出运行中 Machine 的实际映射：cagod 回放实例目录中 hostagent 的事件日志（`ha.stdout.log`，每次启动重建）里的端口转发事件，因此能显示换过的端口和失败的转发。
  - 自动转发跳过 1–1023 端口和系统名称服务（5353 mDNS、5355 LLMNR）；Machine 自己配置的 Port Forward 排在这些规则之前，仍然生效。
  - Windows 上监听使用 `SO_EXCLUSIVEADDRUSE` 而不是上游的 `SO_REUSEADDR`：后者在 Windows 上允许抢占别人正在监听的端口，两台 Machine 会"同时成功"监听同一端口并分摊连接。

### Mount 的共享方式

| 宿主 | 方式 | 说明 |
|---|---|---|
| Windows | reverse-sshfs；Workspace 所在的 Mount 改为同步（见下） | QEMU 的 Windows 版没有 9p 和 virtiofs。 |
| Linux | virtiofs；不可用时 reverse-sshfs | Debian cloud 内核没有 9p 驱动，virtiofs 与 FUSE 是内建的。virtiofsd 随 Cago 发布（上游的静态构建，固定版本并校验哈希，放在 `cago-supervisor` 旁边），宿主无需安装；Cago 对 Lima 的改动（`pkg/driver/qemu/cago_virtiofsd.go`）让 Lima 优先使用环境变量 `CAGO_VIRTIOFSD` 指定的这一份。上游没有 arm64 构建，打包时另行解决。 |
| macOS | virtiofs（vz） | |

- **virtiofsd 一定在沙箱里运行**：沙箱（用户命名空间加 `pivot_root`）防止 Machine 借符号链接或 `..` 逃出共享目录；不带沙箱（`--sandbox none`）等于让 Agent 能读写宿主用户的任何文件，Cago 从不这样运行。Ubuntu 23.10 起默认禁止普通程序创建用户命名空间，因此 Linux 安装包要安装 `packaging/linux/apparmor/cago-virtiofsd`（只为 Cago 自带的 virtiofsd 开放这一项）。cagod 启动时试运行一次 virtiofsd：沙箱起不来（例如未安装该规则）就改用 reverse-sshfs，并在日志中说明原因。
- **只读 Mount 在使用 virtiofs 的 Linux 宿主上暂不可用**：virtiofsd 不支持只读共享，Lima 只能在 Machine 内以只读方式挂载，而 Machine 里的 root 可以重新挂成可写。在解决之前，启动含只读 Mount 的 Machine 会报错，要求改为可写。
- virtiofs 与 9p、SSHFS 一样，宿主上的修改不会触发 Machine 内的文件变化通知。

### Windows 上的 Workspace 同步（ADR-0013，`internal/workspacesync`）

- **哪个 Mount**：Workspace 所在的那个 Mount。它在 Machine 内保留一份 ext4 上的副本，与宿主目录双向同步，不再交给 Lima 挂载；其他 Mount 照旧用 reverse-sshfs。以下情况不同步，退回挂载：该 Mount 内外还嵌套着别的 Mount，或者它的目标是家目录或家目录的上级（开始同步时会清空 Machine 内的副本）。只在 Windows 上启用（cagod 设置 `Runtime.SyncWorkspace`），每台 Machine 可以用 `workspaceSync: false` 关闭。
- **进程**：Mutagen 的同步引擎作为库运行在 `cago-supervisor` 中，状态保存在实例目录的 `sync/`。它经 Cago 自己到 Machine 的 SSH 连接（Lima 的 ssh 选项与密钥）启动 Machine 内的 Mutagen 代理，不读取也不修改用户的 SSH 配置。代理随 Cago 一起构建（`mutagen-agent.Linux-<arch>.gz`），连接时按内容哈希比对，不同才上传到 `~/.mutagen/agents/<版本>/`。
- **cagod 与 supervisor 之间**：cagod 每次启动 Machine 前写入 `sync/workspace-sync.json`（宿主目录、Machine 内路径、读写、忽略规则）；supervisor 把状态写入 `sync/workspace-sync-status.json`。启动 Machine 要等首次同步完成才返回，免得命令在空目录里运行；同步超过 5 分钟毫无进展（例如连不上 Machine）则启动失败。
- **方式**：可写的 Mount 用双向安全模式，两边都改过的文件不覆盖任何一方，记为冲突；只读的 Mount 用单向镜像，Machine 内的修改会被还原。默认忽略依赖和构建目录（`node_modules`、`.venv`、`target` 等），两边各自保留一份。
- **以宿主为准**：新建同步时先清空 Machine 内的副本，再从宿主复制。同步设置变化、恢复快照（Snapshot 不包含 Mount，磁盘回滚后的旧副本不能反过来覆盖宿主）时都重建同步；平时重启 Machine 则接着原来的同步，Machine 停止期间两边的修改都会保留。
- **停止**：supervisor 收到停止信号后，先让同步再做一轮并保存状态（至多 10 秒），再交给 hostagent 关机，因此停机前刚做的修改不会丢失。
- **监听**：Linux 版 Mutagen 只能定期全量扫描，递归监听在 SSPL 许可的部分里。Cago 的 Mutagen 副本（`third_party/mutagen`，subtree，已删除 SSPL 代码）加了自己的 inotify 递归监听（每个目录一个监听，被忽略的目录不加），并据此只重新扫描发生变化的路径。实测 20 万个文件时，空闲 CPU 从 1.2 个核降到 1%，单个改动 2–3 秒到达另一侧；剩余延迟来自每轮同步都要传送、比对完整的文件清单，与文件总数成正比。Machine 内需要足够的 inotify 监听数（黄金镜像负责调高 `fs.inotify.max_user_watches`）。
- **查看**：`cago sync MACHINE` 显示同步状态、冲突和无法同步的路径。
- **CI 覆盖**：与 Lima 一样，被改动的 Mutagen 包（以 "(Cago)" 标注）列在 `.github/workflows/ci.yml` 中单独测试。

## 5. 数据与配置

### 数据目录

| 平台 | 位置 |
|---|---|
| Windows | `%LOCALAPPDATA%\Cago` |
| macOS | `~/Library/Application Support/Cago` |
| Linux | `$XDG_DATA_HOME/cago`（默认 `~/.local/share/cago`） |

环境变量 `CAGO_HOME` 可以覆盖数据目录。

### Installation 的命名空间

一个数据目录就是一个 Installation（见 GLOSSARY）。所有在宿主上全局可见的名字都由它的命名空间派生，因此不同数据目录下的 Cago 互不可见：

- 默认数据目录的命名空间是 `cago`；
- 其他数据目录是 `cago-` 加上数据目录路径 SHA-256 的前 8 个十六进制字符（Windows 上路径不区分大小写）。

由命名空间派生的有：cagod 的端点（见下表），以及系统凭据存储中 Secret 的服务名（Windows 凭据管理器里显示为 `<命名空间>:<来源>/<所属>/<名称>`）。

### cagod 的本地端点

| 平台 | 端点 | 访问控制 |
|---|---|---|
| Windows | 命名管道 `\\.\pipe\<命名空间>-<用户名>` | 受保护的 DACL，只授权当前用户的 SID；拒绝远程客户端 |
| macOS | `<数据目录>/cagod.sock` | socket 所在目录 `0700`，socket 文件 `0600` |
| Linux | `$XDG_RUNTIME_DIR/<命名空间>/cagod.sock`（没有时放在数据目录） | 同上 |

同一个端点只能有一个 `cagod` 监听。

### 宿主信息

"跟随宿主"的语言和时区，在 `cagod` 启动时检测一次：Windows 上读取 `GetUserDefaultLocaleName` 和注册表中的 `TimeZoneKeyName`，再按 Unicode CLDR 的 `windowsZones.xml` 转换为 IANA 时区名（`hack/gen-windowszones` 负责生成映射表）；其他平台读取 `LC_ALL`/`LANG`、`TZ` 和 `/etc/localtime`。检测不到时保持未解析，Machine 使用镜像的默认值。

```
<数据目录>/
├─ machines/<name>/machine.yaml     Machine 配置
├─ identities/<name>/identity.yaml  Identity 配置
├─ identities/<name>/<…>/           由 Cago 管理的 Identity 挂载目录（默认位置）
├─ templates/<name>.yaml            用户的 Template
├─ agents/<name>.yaml               用户自定义或覆盖的 Agent 定义
├─ images/                          Image 缓存
├─ state/                           运行时状态（与配置分开）
└─ lima/                            LIMA_HOME（内部使用，用户不应直接操作）
```

### 配置文件约定

- 所有配置都是人能读懂的 YAML，带 `apiVersion: cago/v1` 和 `kind`（`Machine`、`Identity` 等）；格式变更时必须提供自动迁移。不使用 `cago.dev/v1` 这类域名形式，因为项目并不拥有对应的域名。
- 读取时拒绝未知字段，错误中指出字段路径（如 `egress.proxy`）或行号；YAML 中的 Windows 路径以正斜杠写出（`D:/code/app`），免去转义。
- 代理地址中的密码不得写入 YAML，应作为 Secret 存入系统凭据存储。
- 用户可以直接编辑这些文件，或者用 `cago edit <machine>`；保存和加载时都要做校验。
- Secret 不写入 YAML，YAML 中只保存对系统凭据存储的引用：Windows 凭据管理器、macOS 钥匙串、Linux Secret Service。
- Template 包含 Machine 的全部配置，但只记录"建议绑定的 Identity 名称"，不包含 Identity 的内容；可以导出和导入为单个 YAML 文件。
- 从 Template 创建 Machine 时，配置是复制过来的，之后两者互不影响。
- 内置 Template 与内置 Agent 定义随 Cago 版本一起发布；用户的覆盖和自定义保存在数据目录中，升级时不会被覆盖。

## 6. 核心行为约定

### CLI（ADR-0011）

- `cago <machine>`：进入 Machine 的 shell。
- `cago <machine> <command...>`：在 Machine 中执行任意命令，例如 `cago work claude`。
- `cago run <machine> -- <command...>`：无歧义的完整写法，供脚本使用。
- 子命令优先；Machine 名称不能使用保留字。名称不区分大小写，统一存为小写，只能包含 `[a-z0-9-]`，以字母开头。
- 退出码、标准输入输出、TTY 原样透传。

### 执行命令

- Machine 未运行时自动启动并显示进度；命令结束后 Machine 继续运行。可以选择开启"空闲自动停止"，默认关闭。
- 工作目录依次按以下规则确定：宿主当前目录位于某个 Mount 内 → 进入 Machine 内的对应路径；否则进入 Workspace；都没有则进入家目录。
- Machine 内的默认用户是 `cago`，家目录为 `/home/cago`（ADR-0009）。

### Image 与 Tool（ADR-0014）

- Machine 的 `image` 为 `golden`（默认）或 `minimal`；`tools` 在默认 Tool 之上追加，或改变其版本（`- bun`、`- node: 22`）；`defaultTools: false` 去掉默认 Tool。
- 内置 Tool 在 `internal/builtin/tools/`，用户自定义的放在数据目录的 `tools/`，同名时用户的优先。默认 Tool：`build-tools`、`cjk-fonts`、`curl`、`git`、`jq`、`node`（Node.js 官方发布，默认 24，可选 22；npm 全局目录在 `~/.npm-global`）、`ripgrep`、`unzip`；可选：`bun`、`uv`。
- 启动 Machine 时，每个 Tool 生成一个 Provision Script（`export VERSION=...` 加上 Tool 的脚本），排在语言设置之后、用户的 Provision Script 之前；脚本开头检查是否已满足，满足即退出。版本改变时脚本内容随之改变，于是重新执行，替换旧版本。
- Offline 模式的 Machine，若有需要联网、而 Image 中没有的 Tool（Golden Image 只含默认 Tool 的默认版本），启动时即报错。
- 两种 Image 都由 `.github/workflows/images.yml` 在 CI 中以 virt-customize 从 Debian 官方 genericcloud 镜像构建（`images/debian13/build.sh`，不开机），每周一次以带上安全更新，发布为 GitHub Release `image-debian13-YYYYMMDD`。Minimal Image 加上 Cago 自身所需（`rsync`、`sshfs`、调高的 inotify 监听数，关闭 apt 定时任务）；Golden Image 再加上默认 Tool。Cago 使用的版本及其 sha512 写在 `internal/images`，更新它需要一次提交。可以用 `from_run` 发布之前某次运行已构建的镜像，不必重新构建。
- 虚拟机的 CPU 型号在硬件加速时为 `host`，Windows 上也是（WHPX）：Lima 上游在 Windows 上默认用 `qemu64`，它缺少 SSE4.2/AVX，Bun 等程序无法运行，Cago 改掉了这一默认值（[#2](https://github.com/kakala666/Cago/issues/2)）。

### Identity 与 Machine 的合并

- 一台 Machine 最多绑定一个 Identity；新建 Machine 默认不绑定任何 Identity（ADR-0007）。
- 环境变量：同名时 Machine 覆盖 Identity。
- Mount：两层的 Mount 合并在一起；挂载目标相同时，与环境变量一致，Machine 优先。
- 脚本：先执行 Identity 的，再执行 Machine 的。Provision Script 只在创建后执行一次，Startup Script 每次启动都执行；默认以 `cago` 用户运行，可以单独设为以 root 运行。
- 多台 Machine 共用同一个 Identity 时，其挂载目录实时共享读写；也可以设为只读。
- SSH 私钥默认通过 ssh-agent 转发使用，不以文件形式进入 Machine；用户也可以显式挂载 `~/.ssh`，Cago 不加阻止（ADR-0007）。
  - 实现（`internal/sshagent`）：Identity 的 `ssh.keys` 由 `cago-supervisor` 读入内存，作为该 Machine 专属的 agent 提供（带口令的私钥暂不支持，提示改用 `ssh.hostAgent`）；`ssh.hostAgent` 则把每个连接转给宿主用户自己的 agent（Windows 为 `\\.\pipe\openssh-ssh-agent`，其他系统为 `SSH_AUTH_SOCK`）。配置文件中只有私钥路径。
  - 通道：网络栈内部的专用地址 `192.168.5.4:6010` 由 supervisor 进程内直接应答，宿主上不监听任何端口，也不受 Host Access 约束。Machine 内由 systemd 的 `systemd-socket-proxyd` 把 `/run/cago/ssh-agent.sock`（属主 cago，权限 0600）转到该地址，并设置 `SSH_AUTH_SOCK`，所有进程（不只交互会话）都能使用。agent 中钥匙的注释只是文件名，不透露宿主上的路径。

### Agent

一个 Agent 定义包含：名称与说明、安装命令、更新命令（可选）、配置目录预设（Machine 内的路径，供 Identity 一键挂载）、所需的环境变量名、启动命令。内置 Agent 与用户自定义的 Agent 地位相同。Agent 在创建 Machine 时安装（ADR-0006），默认不自动更新，可以按 Agent 单独设置。

- 配置目录必须位于 `~` 之内；一键挂载时，`~/<相对路径>` 映射到宿主基准目录下的 `<相对路径>`（基准目录为 Cago 管理的 Identity 目录，或宿主用户的家目录）。
- 内置 Agent 与内置 Template 以 YAML 文件形式放在 `internal/builtin/`，编译进程序。内置 Agent 用 `npm install -g` 安装且不带 `sudo`：**黄金镜像必须把 npm 全局目录设在 `~` 之内**，这样无需 root 权限，Agent 也能自我更新。

### 配置修改

- 可以修改：CPU、内存、Mount、Workspace、Egress、Host Access、Identity、Locale、脚本、环境变量。**下次启动 Machine 时生效。**
- Port Forward 的修改在运行中立即生效。
- 不可修改：Image 与 CPU 架构；磁盘只能扩容，不能缩小。

### Locale

包括系统语言、时区和对应的字体包；时区默认跟随宿主。

## 7. 网络

- **Egress**：取值为 Direct、Proxy、Offline。Proxy 模式在宿主侧的用户态网络中强制执行，代理不可用即断网，DNS 也经由代理解析（ADR-0003）。第一版支持 HTTP、HTTPS、SOCKS5（含认证，认证信息作为 Secret 保存），协议实现可插拔，以后会扩展。代理地址可以填宿主的 `127.0.0.1`。
- **Host Access**：默认关闭，按端口开放；Proxy 模式下，访问宿主的流量不经过代理。
- **Port Forward**：默认自动转发到宿主 `127.0.0.1` 上的同一端口；端口被占用时换一个空闲端口并告知用户。也支持手动配置固定规则，包括对局域网开放。
- 每台 Machine 拥有独立的网络栈实例，Machine 之间网络互相隔离。

## 8. 界面语言

CLI 输出与 UI 都提供中文和英文，默认跟随系统语言，可以手动切换。代码标识符、API、日志的关键字段一律使用英文，即术语表中的标准写法。

## 9. 待验证与待定事项

| 事项 | 状态 | 说明 |
|---|---|---|
| Windows 目录挂载方案 | 已实现（ADR-0013） | Workspace 用 Mutagen 同步引擎双向同步到 Machine 内的 ext4，其他 Mount 用 reverse-sshfs，见第 4 节。用户看到的仍然只是 Mount。 |
| Windows 控制通道 | 已实现（[#1](https://github.com/kakala666/Cago/issues/1)） | 见第 4 节"guest agent 通道"。 |
| genericcloud 内核驱动 | 部分已验证 | 内核 6.12 cloud 版：没有 9p，virtiofs 与 FUSE 内建（因此 Linux 宿主改用 virtiofs）。vsock 和以后的图形需求仍待确认，必要时在黄金镜像中改装通用内核。 |
| 黄金镜像预装软件 | 已完成 | Minimal 与 Golden Image 都预装 `rsync`、`sshfs`（否则 Lima 第一次开机现场 `apt-get` 安装，Offline 或代理不通时装不上，CI 上曾因此开机 8 分钟），并调高 `fs.inotify.max_user_watches`。 |
| 遥测 | 待定 | 目前不做。如果以后加入，只能使用首次启动时随机生成的 UUID 区分安装，不得使用任何能识别用户的信息（git 凭证、用户名、机器信息等）。 |

## 10. 路线图

| 里程碑 | 内容 |
|---|---|
| **M1** CLI 预览版 | 解决 Windows 挂载与控制通道；`cagod` + CLI；Machine、Identity、Template、Agent；Egress；Debian 13 黄金镜像 |
| **M2** 1.0 | Tauri 桌面 UI |
| **M3** | macOS（Virtualization.framework）与 Linux（QEMU/KVM） |
| 之后 | GUI 应用单窗口转发、更多代理协议、在线 Agent 目录、可选的 Hyper-V 后端 |
