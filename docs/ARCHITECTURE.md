# Cago 架构

本文描述 Cago 的整体结构、分层和依赖规则、目录划分，以及核心的行为约定。术语以 [GLOSSARY.md](../GLOSSARY.md) 为准，每项重要决策的背景见 [docs/adr/](./adr/)。

## 1. 进程模型

```
┌─ 桌面界面（Wails）─┐   ┌─ 命令行 cago ─┐
└────────┬──────────┘   └──────┬───────┘
         └── 本地 gRPC API（Windows：命名管道；macOS/Linux：Unix socket）──┐
                                                                         ▼
                         cagod（常驻服务，命令行按需在后台启动）
                         ├─ 机器、身份、模板、工具的管理
                         ├─ 镜像的下载、校验和缓存
                         ├─ 机密的读写（系统凭据存储）
                         └─ 为每台运行中的机器拉起一个监管进程 ──┐
                                                                ▼
                         cago-supervisor（监管进程，每台机器一个）
                         ├─ 虚拟机进程（QEMU+WHPX / Virtualization.framework / QEMU+KVM）
                         ├─ 用户态网络和出口的强制执行
                         ├─ 挂载的同步、端口转发、ssh-agent 转发
                         └─ 与机器里 Lima guest agent 的控制通道
                                                                ▼
                         机器（Debian 13 镜像 + Lima guest agent）
```

- 机器的生命周期独立于界面和命令行：关掉界面后机器照常运行（ADR-0004）。
- `cagod` 是唯一持有状态的进程，命令行和界面都不直接读写配置目录和存储目录。例外有两个：一是 cagod 的日志，命令行或界面在后台启动 cagod 时创建配置目录，并把 cagod 的输出追加到其中的 `cagod.log`（见 §2）；二是界面自身的偏好（语言、窗口大小和位置等），界面直接读写 `<配置目录>/ui.yaml`，它不是业务状态，cagod 不读它（见 §9）。
- 监管进程基于 Lima 的 hostagent 实现，Lima 的 `StartWithPaths` 允许调用方指定它的可执行文件路径。

## 2. 分层与依赖规则

```
入口层     cmd/*、internal/cli、internal/ui、internal/server、ui/
   ↓
应用层     internal/app          用例编排；在这里定义它需要的接口
   ↓
领域层     internal/domain       纯模型、校验、默认值；不做 IO
   ↑ 按接口反向依赖
适配层     internal/runtime/lima、internal/images、internal/store、internal/platform ……
```

依赖规则由 golangci-lint 的 `depguard` 在 CI 中强制检查：

| 包 | 允许依赖 |
|---|---|
| `internal/domain` | 只用标准库，以及 `controlchar` |
| `internal/app` | `domain`，以及自己定义的接口 |
| `internal/runtime/lima`、`internal/supervisor` | `domain`、Lima、`realpath` |
| `internal/server` | `app`、`api`、`domain`（用例的参数和返回值）；例外：`config`，见下 |
| `internal/cli` | `client`、`api`、`i18n`；例外：`hostsetup`，见下 |
| `internal/ui` | `client`、`api`、`i18n`、`config`、`domain` 的纯类型、`realpath`；不 import Wails，见 §10 |
| `internal/realpath` | 只用标准库和 `golang.org/x/sys` |
| `internal/client/autostart`（在后台启动 cagod） | 只有 `cmd/*` 可以 import 它 |
| 其他所有包 | **禁止 import Lima**（`github.com/lima-vm/lima/...`） |

入口层有三个例外，depguard 的规则（`server-layer`、`cli-layer`）只禁止访问适配层的 `runtime`、`store` 等包，所以允许它们：

- **命令行可以调用宿主设置**（`internal/hostsetup`）：`sudo cago setup` 要用管理员权限改宿主（例如安装 virtiofsd 的 AppArmor 配置），不能交给以普通用户运行的 cagod，只能由命令行直接做。
- **命令行和界面写 cagod 的日志**：命令行或界面在后台启动 cagod 时，先创建配置目录，再把 cagod 的标准输出和标准错误追加到 `<配置目录>/cagod.log`。日志必须在 cagod 启动之前由启动它的一方打开：cagod 在初始化完成前崩溃或报错退出时，它的输出只能这样记下来，启动它的一方再据此报告原因和日志位置（见 §6 的"cagod 的后台启动"）。它们不读写配置目录里的其他内容（版本不一致的提示只给出 `cagod.pid` 的路径，不读它）。

"确保 cagod 在运行"由两个包分担，命令行和界面共用：

- `internal/client` 的 `Ensure`：先连接；连不上就调用传入的启动函数，等 cagod 应答；启动失败时返回带原因和日志位置的 `StartError`；连上已在运行的 cagod 后比对版本，不一致时给出提示的内容（`VersionMismatch`）。它不自己启动进程，文案由调用方用 `internal/i18n` 翻译。
- `internal/client/autostart`：真正启动进程的一方，在后台启动可执行文件旁边的 `cagod`（经 `internal/platform` 的 `StartDetached`）。只有 `cmd/*` 的入口可以 import 它（depguard 的 `cagod-autostart` 规则）：`cmd/cago` 把它作为启动函数交给 `internal/cli`，`cmd/cago-ui` 用它确保 cagod 在运行后再把连接交给 `internal/ui`，`internal/ui` 不直接启动进程。
- **服务层可以使用配置格式**（`internal/config`）：YAML 是 API 契约的一部分，服务层要按配置格式解析和输出机器、身份等的 YAML，并把格式错误映射成 API 的错误。
- **界面的 Go 服务也可以使用配置格式**（`internal/ui` → `internal/config`）：界面的表单要把 API 给的 YAML 转成结构化数据，保存时再转回 YAML，用的是和 cagod 同一份解析代码，前端不碰 YAML。

其他约定：

- **Lima 的类型不越过适配层**：`limatype.Instance` 这类类型不能出现在 `app`、`api` 或界面里。
- **平台差异集中处理**：路径、进程间通信、系统服务注册、凭据存储等放在 `internal/platform`，用构建标签区分；业务代码里不出现 `runtime.GOOS` 判断。
- **接口定义在使用方**：只有真的存在第二种实现（包括测试用的假实现）时，才为它定义接口。
- **不建 `pkg/`、`utils/`、`common/`**：所有代码放在 `internal/`，工具函数跟着使用它的包走。
- **单一 Go 模块**：根目录一个 `go.mod`，`replace github.com/lima-vm/lima/v2 => ./third_party/lima`（Mutagen 同理）。
- **分层也是为了可测试**：领域层是纯函数，应用层用假实现测试，所以默认测试不需要任何真实环境。测试约定见 [TESTING.md](./TESTING.md)（ADR-0012）。

## 3. 目录结构

```
Cago/
├─ api/cago/v1/            gRPC/proto 定义（对外契约）；生成的代码在 api/gen/
├─ cmd/                    只放 main：组装依赖，然后交给 internal
│  ├─ cago/                命令行
│  ├─ cagod/               常驻服务
│  ├─ cago-supervisor/     监管进程，每台机器一个
│  └─ cago-ui/             桌面界面（Wails v3，ADR-0005）；launcher/ 是 Linux 上的启动脚本
├─ internal/
│  ├─ domain/              机器、身份、模板、工具、挂载、出口……的模型和校验
│  ├─ app/                 用例：创建、启动、停止、执行命令、快照……
│  ├─ config/              YAML 的解析和格式化、apiVersion 迁移
│  ├─ builtin/             内置工具（YAML，编译进程序）
│  ├─ runtime/
│  │  ├─ lima/             ★ Lima 适配层：domain → lima.yaml，以及生命周期操作
│  │  └─ fake/             测试用的假运行时
│  ├─ supervisor/          ★ 基于 Lima hostagent 的监管进程，以及 Cago 的扩展
│  ├─ egress/              用户态网络栈和出口的强制执行
│  ├─ guestagent/          经网络栈连到机器里 guest agent 的通道
│  ├─ sshagent/            每台机器专属的 ssh-agent
│  ├─ mountsync/           挂载的同步（内嵌 Mutagen）
│  ├─ images/              Cago 镜像的版本和校验值
│  ├─ secrets/             机密的存取
│  ├─ hostsetup/           需要管理员的一次性宿主设置（sudo cago setup）
│  ├─ store/               配置文件的持久化
│  ├─ server/              gRPC 服务（薄层：API ↔ app）
│  ├─ client/              gRPC 客户端，确保 cagod 在运行（autostart/ 在后台启动它）
│  ├─ cagodtest/           测试用的进程内 cagod（只给测试用）
│  ├─ cli/                 命令行的命令定义（薄层：只调用 client）
│  ├─ ui/                  桌面界面的 Go 服务，供前端调用（薄层：只调用 client）
│  ├─ i18n/                中英文文案
│  ├─ controlchar/         说明和显示名里控制字符的规则（只用标准库，各层共用）
│  ├─ realpath/            路径经符号链接和 junction 通向哪里（Lima 适配层和界面共用）
│  └─ platform/            平台差异（构建标签）
├─ ui/                     桌面界面的前端：src/，以及 Wails 从 internal/ui 生成的 bindings/（见 §10）
├─ images/debian13/        镜像的构建脚本
├─ third_party/lima/       Lima（subtree）
├─ third_party/mutagen/    Mutagen（subtree，已删掉 SSPL 代码）
├─ test/e2e/               端到端测试
├─ docs/                   ARCHITECTURE.md、TESTING.md、adr/
├─ hack/                   开发脚本：构建、代码生成、镜像的工具脚本
├─ GLOSSARY.md
├─ .golangci.yml
└─ go.mod
```

### 预览版发布包

`.github/workflows/release.yml` 在推送标签 `v<版本>` 时（或手动运行，此时由它创建标签）构建发布包，发布为同名的 GitHub Release；版本带后缀（如 `v0.1.0-preview.1`）时是预发布。每个平台在自己的 runner 上原生运行 `hack/build`（Linux arm64 用 arm64 runner），版本号经环境变量 `CAGO_VERSION` 交给 `hack/build`，由它用 `-ldflags -X` 写进 `internal/version`，`_output/bin/` 的内容加上 `LICENSE`、`NOTICE` 打包成：

- Windows x64：`cago-<版本>-windows-amd64.zip`，含自带的 QEMU（`qemu/`）；
- Linux x64、arm64：`cago-<版本>-linux-<架构>.tar.gz`，含随 Cago 发布的 virtiofsd，不含 QEMU（ADR-0016）。

两种发布包都含桌面界面 `cago-ui`（见下面"桌面界面的构建"）。打包后先检查必需的文件都在，再像用户那样解压并运行 `cagod -version` 和 `cago-ui -version`，确认版本号写对了。所有发布包的 SHA-256 汇总在 `SHA256SUMS` 里，也写进发布说明。

### 桌面界面的构建

`hack/build` 默认也构建桌面界面：先 `pnpm -C ui install --frozen-lockfile` 和 `pnpm -C ui build`（前端构建到 `ui/dist/app`），再 `go build ./cmd/cago-ui` 把它嵌入。`cago-ui` 用 `production` 标签构建（不带开发工具和开发服务器的代理）；版本号和别的命令一样来自 `CAGO_VERSION`，而且和 Windows 的 `-H windowsgui` 合在同一个 `-ldflags` 里，因为第二个 `-ldflags` 会覆盖第一个（所以版本号不再经 `GOFLAGS` 传入）。不用界面的 CI 任务（集成测试、端到端测试）运行 `hack/build -ui=skip`，不需要 Node 和 pnpm；`-ui=only` 只构建界面。`cagod`、`cago`、`cago-supervisor` 的构建方式不变。

| | Windows | Linux |
|---|---|---|
| 构建 | `CGO_ENABLED=0`，`-H windowsgui`（不弹控制台窗口） | `CGO_ENABLED=1`，需要 C 编译器和 GTK 4、WebKitGTK 6.0 的开发包（`libgtk-4-dev libwebkitgtk-6.0-dev`） |
| 发布包里 | `cago-ui.exe` | `cago-ui`（启动脚本）和 `cago-ui-bin`（程序），放在 `cagod` 旁边：界面在同一目录里找 `cagod` 并在后台启动它 |
| 运行时需要 | WebView2 运行时（Windows 11 自带） | GTK 4、WebKitGTK 6.0（Debian 12、Ubuntu 24.04 及以上） |

**Linux 上缺少 GTK 4 或 WebKitGTK 6.0 的提示由启动脚本给出**，不放进 `cago doctor`。cgo 构建的程序直接链接这两个库，缺少时动态链接器在程序的第一行代码之前就失败，只留下一句 `error while loading shared libraries`，程序自己没有机会解释；而 `cago doctor` 是给机器用的检查，用户打不开界面时不会想到去运行它，界面也不影响机器能否运行。所以发布包里的 `cago-ui` 是一个 sh 脚本（源码在 `cmd/cago-ui/launcher/cago-ui.sh`）：先用 `ldd` 看 `cago-ui-bin` 有没有找不到的库，有就列出缺少的库和常见发行版的安装命令（和 `cago doctor` 一样列 Debian/Ubuntu、Fedora、Arch Linux、openSUSE），以非零状态退出；没有就 `exec` 程序，参数原样传过去。`ldd` 不存在或判断不了时（例如别的 libc）照常运行程序，不因为检查本身挡住用户。提示的语言和命令行的规则相同：`CAGO_LANG`，否则 `LC_ALL`/`LANG`（§9）。没有用 Wails 的 purego 后端（运行时才加载 GTK，能自己报告缺少的库）：它在 v3.1 里还是实验性的。

CI 的 `ui` 任务在 Windows 和 Linux 上：运行前端的 `pnpm -C ui check`（类型检查、ESLint 含分层规则、Stylelint、Prettier、Vitest），`go generate ./cmd/cago-ui` 重新生成绑定并与提交的比较，再用 `hack/build -ui=only` 构建界面并运行 `cago-ui -version`（Linux 上经过启动脚本）。

## 4. 与 Lima 的关系

### 基本做法

- Lima 以 `git subtree --squash` 并入 `third_party/lima`，不改模块路径（ADR-0001）。
- 同步上游：`git subtree pull --prefix=third_party/lima https://github.com/lima-vm/lima master --squash`，大约每月一次。
- 对 Lima 的改动要小而集中，代码里以 "(Cago)" 标注，并逐条记录在本节。通用的改进优先提交给上游。
- Lima 是独立的 Go 模块，`go test ./...` 不包含它。CI 另外运行被 Cago 改过的 Lima 包；新增改动时，要把包加进 `.github/workflows/ci.yml` 的列表。
- Lima 仓库带有 git 子模块（`hack/bats/lib/*`，Lima 自己集成测试用的 bats 库）。subtree 会带进这些子模块指针，所以 Cago 根目录的 `.gitmodules` 为它们登记了路径；Cago 不需要初始化它们。Lima 新增子模块时，要同步更新 `.gitmodules`，否则 CI 检出会失败。
- 用户只接触 Cago 的配置格式，`internal/runtime/lima` 负责把它翻译成 `lima.yaml`。
- Cago 用存储目录的 `lima/` 作为 `LIMA_HOME`，与用户自己装的 Lima 互不干扰。Lima 的下载缓存也通过 `LIMA_CACHE_HOME`（Cago 的改动）放在存储目录的 `images/` 下，所以设置 `storage` 就能把镜像、虚拟机磁盘和日志一起放到别的盘。

### 使用 Lima 时要注意的事

- **`yqutil` 的全局状态加了锁（Cago 的改动）**：`yqutil.ValidateContent` 和 `EvaluateExpressionWithEncoder` 每次都替换 yq 全局的日志后端（后者出错时还要读它），`limayaml.Unmarshal` 和 `store.Inspect` 都经过前者，cagod 会并发调用它们（例如同时查看几台机器）。改动在 `pkg/yqutil` 里加一把包级的锁，包住这两个函数里用全局状态的部分，适配层不再自己加锁。这个问题适合提交给上游修复。
- **新建中的机器还没有创建**：`instance.Create` 在原处写 `lima.yaml`（不是写临时文件再改名），失败时还会删掉实例目录。适配层在它返回之前把这台机器当作"从未启动"（`not-created`），不去读这个目录，状态查询不会读到半个文件。
- **hostagent 的生命周期**：Lima 用 `exec.CommandContext(ctx)` 启动 hostagent，ctx 结束时会杀掉它。`limactl` 里 ctx 与命令同生命周期；cagod 里 ctx 只属于一次请求，所以适配层传入 `context.WithoutCancel(ctx)`，机器不随请求结束而停止。
- **时区**：Lima 在 Windows 上不会自动跟随宿主时区（`hostTimeZone()` 返回空）。"跟随宿主"由 Cago 的平台层解析成具体的 IANA 时区名，再交给翻译层。

### Cago 自带的 QEMU（Windows）

- Windows 上，Cago 自带一份打过补丁的 QEMU（`cago-whpx-nested`，源码在 [CagoDev/QEMU](https://github.com/CagoDev/QEMU)），放在 cagod 旁边的 `qemu/` 目录，不用也不受用户装的 QEMU 影响。cagod 启动时把它放在自己 `PATH` 的最前面：Lima 从 `PATH` 里找 `qemu-system-*` 和 `qemu-img`，QEMU 从自己所在的目录加载 DLL 和固件，监管进程继承 cagod 的环境。它缺失或不完整（例如没取到它的开发构建、发布包没解压完整）时，不退回宿主上可能有问题的 QEMU：宿主检查报告失败并说明如何获取，启动机器和操作快照（要用 `qemu-img`）都直接报错，提示运行 `cago doctor`（适配层的 `Runtime.CagosQEMU`）。
- 补丁修的是 WHPX 在嵌套虚拟化下的问题：部分 Windows 11 22H2（build 22621）主机在处理器特性里报告支持嵌套虚拟化，却不认识对应的分区属性，原版 QEMU 11.1 因此启动失败（[QEMU #4383](https://gitlab.com/qemu-project/qemu/-/work_items/4383)）；另外，原版 11.1.0 在嵌套虚拟化下用 `-cpu host` 时固件可能崩溃（CI 的 runner 就是嵌套虚拟化）。有了这份 QEMU，中断控制器留在 WHPX 里（`kernel-irqchip` 开启），CPU 型号用 `host`。
- 发布在 Cago 仓库的 Release `qemu-<版本>-cago<n>`：安装包和内容相同的免安装 zip。`hack/build` 下载 zip、核对写死的 sha512、解压到 `_output/bin/qemu/`；CI 不另装 QEMU。
- Linux 上不自带 QEMU，使用宿主自己装的 `qemu-system-<arch>`，跟着发行版的安全更新走（ADR-0016）。宿主检查确认它的版本和当前用户对 `/dev/kvm` 的访问权限，不满足时给出安装或修复命令。

### Cago 对 Lima 的改动

- **日志文件句柄**（`pkg/instance/start.go`）：上游启动 hostagent 后不关闭父进程一侧的日志文件句柄。`limactl` 很快退出，所以没问题；cagod 常驻，在 Windows 上会导致实例目录删不掉。改为启动后立即关闭。
- **停止机器一定会结束**（`pkg/hostagent/events`）：上游的平滑停止曾在 Windows 上越过自己的期限一直阻塞（等待跟踪日志文件的协程退出），并因此一直占着机器的锁。改为不再等待该协程。适配层另外给平滑停止设了 7 分钟上限，超时或失败就强制停止。Lima 的强制停止只记录日志、不返回错误，所以适配层在强制停止后最多等 10 秒，确认 hostagent 和驱动进程（实例的 `HostAgentPID`、`DriverPID`）都已退出；还有进程在，停止就报错并列出进程号，不报告"已停止"。
- **Windows 上的强制停止**（`pkg/osutil/osutil_windows.go`）：上游的 `SysKill` 在 Windows 上不管什么信号都发 Ctrl+Break，只有调用方和目标共用一个控制台时才送得到；送不到时强制停止什么也不做，虚拟机进程照常运行。改为 `SigKill` 用 `TerminateProcess` 直接结束进程，`SigInt` 仍发 Ctrl+Break。
- **cidata.iso 的临时目录**（`pkg/iso9660util`）：上游每次生成 cidata.iso，都在临时目录留下一个和 ISO 一样大（约 30 MB）的工作目录，每启动一次就多一个。改为生成后删除。
- **CPU 型号**（`pkg/driver/qemu/qemu.go`）：硬件加速时用 `-cpu host`，Windows（WHPX）上也是。上游在 Windows 上、QEMU 11.1.1 之前用 `qemu64`，它没有 SSE4.2 和 AVX，Bun 这类程序跑不起来（[#2](https://github.com/kakala666/Cago/issues/2)）。上游这样做是为了避开 QEMU 11.1.0 在嵌套虚拟化下的一个回归，Cago 自带的 QEMU 修好了它（见上）。
- **启动进度**：Lima 的下载进度条和 hostagent 事件只画在 `limactl` 的终端上，cagod 拿不到。增加两个经 context 传入的回调：`downloader.WithProgress`（`pkg/downloader`，HTTP 下载每写入一段就报告已下载和总字节数）和 `instance.WithEventHandler`（`pkg/instance/start.go`，启动时把 hostagent 的每个事件也交给调用方）。适配层据此上报启动进度，见第 7 节"事件流"。
- **网络**（`pkg/driver/qemu/cago_netstack.go`）：让 QEMU 接到 Cago 自己的网络栈，见第 7 节。
- **guest agent 通道**（`pkg/driver/qemu/cago_guestagent.go`）：见下文。
- **virtiofsd**（`pkg/driver/qemu/cago_virtiofsd.go`）：优先使用环境变量 `CAGO_VIRTIOFSD` 指定的、随 Cago 发布的 virtiofsd，见第 5 节。
- **端口转发**（`pkg/portfwd`）：
  - 机器里新出现的 TCP 监听端口，自动转发到宿主 `127.0.0.1` 的同号端口。这个端口已被宿主程序或另一台机器占用时，换一个空闲端口，并在事件里报告实际地址。用户明确配置的端口转发不会换端口，被占用就直接报告失败。
  - `cago ports <机器>` 列出运行中机器的实际映射：cagod 回放实例目录里 hostagent 的事件日志（`ha.stdout.log`，每次启动重建）中的端口转发事件，所以能显示换过的端口和失败的转发。
  - 自动转发跳过 1–1023 端口和系统的名称服务端口（5353 mDNS、5355 LLMNR）。机器自己配置的端口转发排在这些规则之前，仍然生效。
  - Windows 上监听用 `SO_EXCLUSIVEADDRUSE`，而不是上游的 `SO_REUSEADDR`。后者在 Windows 上允许抢占别人正在监听的端口，两台机器会"同时成功"监听同一个端口并分摊连接。
  - macOS 上，上游把 `127.0.0.1` 的 1024 以下端口改为监听 `0.0.0.0` 再过滤（"伪回环"）。换端口时请求的端口 `0` 不算在内（`listener_darwin.go`），否则报告出来的实际地址会是 `[::]:<端口>`。

### guest agent 通道

（[#1](https://github.com/kakala666/Cago/issues/1)，`internal/guestagent`）QEMU 的 Windows 版没有 vsock，上游在 Windows 上改用 virtio-serial，并注明它不完全可靠（lima-vm/lima#2064）。Linux 上，上游由 ssh 命令把 guest agent 的 Unix socket 转发到宿主，而 Windows 的 ssh 做不到这一点。

Cago 在所有宿主上都改为：监管进程经自己的网络栈，在进程内直接连到机器的 sshd（`Network.DialGuest`，宿主和机器里都不多开端口），用 Lima 的密钥登录后，以 SSH 的 Unix socket 转发连到 `/run/lima-guestagent.sock`。所有连接共用一条 SSH 连接，断开后（例如机器重启）自动重连。guest agent 不再配置串口。端口转发的数据默认也经过这条通道（Lima 的 gRPC 隧道）；机器上网不经过它。

### 监管进程的驱动接入点

监管进程只通过一个接口接入在它进程里运行的虚拟机驱动：驱动接入接口（`supervisor.DriverHooks`），包含三件事：

- 把网络栈的 socket 交给驱动（`UseNetworkSocket`），让网卡接到 Cago 的网络栈，出口在这里强制执行；
- 设置和撤销 guest agent 拨号器（`SetGuestAgentDialer`，传 nil 即撤销）；
- 把随 Cago 发布的 virtiofsd 路径交给驱动（`UseVirtiofsd`），没有随附的就不设置。

组装入口 `supervisor.Start` 接收实例信息、驱动接入接口、Lima 的私钥路径和 virtiofsd 所在目录，依次设置 virtiofsd、启动网络栈、接好 guest agent 通道；返回的 `Wiring` 提供 `ExposeSSH`（hostagent 拿到 SSH 端口后转发进机器）和 `Stop`（先撤销拨号器，再关闭网络栈，防止拨号器泄漏到下一台机器）。hostagent 命令调用它。

目前只有 QEMU 一种实现（`internal/supervisor/qemu.go`），它包装上面列出的 Cago 对 Lima QEMU 驱动的改动；监管进程里只有这一处引用这些扩展点。组装入口用假的驱动接入实现做单元测试。

以后接入 vz 时要补的东西：

- **注册 vz 驱动**：监管进程目前只导入 QEMU 驱动；要导入 Lima 的 vz 驱动，并按后端选择 vz 的驱动接入实现。
- **网络栈**：vz 的网卡只能接 datagram socket（每个数据报一个以太网帧），而网络栈现在按 QEMU 的 stream 帧格式（带长度前缀）接收连接（`egress.Network.AcceptQEMU`）。要让网络栈改用 datagram socket，gvisor-tap-vsock 有现成的接法；帧格式的抽象等那时再做。
- **guest agent 通道**：要么给 vz 驱动加上和 QEMU 一样的扩展点，接受 Cago 的拨号器（经网络栈的 SSH 连接），要么沿用 vz 自己的 vsock；无论哪种，vz 的驱动接入实现都要满足"停止后撤销"。
- **签名**：使用 Virtualization.framework 的进程（监管进程）要带 `com.apple.security.virtualization` 权限签名。

## 5. 挂载

### 共享方式

不设置同步的挂载以共享方式接入：

| 宿主 | 方式 | 说明 |
|---|---|---|
| Windows | reverse-sshfs | QEMU 的 Windows 版没有 9p 和 virtiofs。 |
| Linux | virtiofs；不可用时 reverse-sshfs | Debian cloud 内核没有 9p，virtiofs 和 FUSE 是内建的。virtiofsd 随 Cago 发布（上游的静态构建，固定版本并校验哈希，放在 `cago-supervisor` 旁边），宿主不用安装。上游只发布 x86_64 的构建；arm64 的由 Cago 用同一个版本、同样的方式（静态、musl）在 CI 里构建（`.github/workflows/virtiofsd.yml`），发布为 Release `virtiofsd-<版本>-cago<n>`。 |
| macOS | virtiofs（vz） | 规则已写好，但 vz 驱动尚未注册，cagod 启动时报错"尚不支持"。 |

虚拟机类型、共享方式、是否使用自带的 QEMU 由 Lima 适配层的后端选择（`SelectBackend`）按宿主的操作系统和 virtiofsd 的试运行结果一处决定，cagod 的入口只调用它。

- **virtiofsd 一定在沙箱里运行**：沙箱（用户命名空间加 `pivot_root`）防止机器借符号链接或 `..` 逃出共享目录。不带沙箱（`--sandbox none`）等于让机器能读写宿主用户的任何文件，Cago 从不这样运行。Ubuntu 23.10 起默认禁止普通程序创建用户命名空间，所以要以管理员身份运行一次 `sudo cago setup`：它把 AppArmor 规则（`internal/hostsetup/cago-virtiofsd.apparmor`，只为 Cago 自带的 virtiofsd 开放这一项）写进 `/etc/apparmor.d/` 并加载；没有启用 AppArmor 的宿主和其他平台什么都不用做。cagod 启动时试运行一次 virtiofsd：沙箱起不来（例如没运行过 `cago setup`）就改用 reverse-sshfs，并在日志里提示运行它；`cago doctor` 的 virtiofsd 检查也会给出同样的提示（见下文"宿主检查"）。
- **使用 virtiofs 的 Linux 宿主上，只读挂载暂时不可用**：virtiofsd 不支持只读共享，Lima 只能在机器里以只读方式挂载，而机器里的 root 可以重新挂成可写。在解决之前，启动带只读挂载的机器会报错（`app.ReadOnlyMountError`，API 的原因代码 `read-only-mount`），报错说明原因，并建议改为可写（`writable: true`）或改为同步（`sync: true`，机器里保存一份跟随宿主变化的副本）。
- 共享方式下，宿主上的修改不会触发机器里的文件变化通知（virtiofs、9p、SSHFS 都是如此）。

### 同步（ADR-0013，`internal/mountsync`）

- **哪些挂载**：设置了 `sync: true` 的挂载，任何宿主都可以。它在机器里保留一份 ext4 上的副本，与宿主目录双向同步，不再交给 Lima 挂载。家目录及其上级目录、与别的挂载互相嵌套的目录不能设为同步（开始同步时会清空机器里的副本），校验时报错。
- **进程**：Mutagen 的同步引擎作为库运行在监管进程里，状态保存在实例目录的 `sync/`。它经 Cago 自己到机器的 SSH 连接（Lima 的 SSH 选项和密钥）启动机器里的 Mutagen 代理程序，不读取也不修改用户的 SSH 配置。代理程序随 Cago 一起构建（`mutagen-agent.Linux-<arch>.gz`），连接时按内容哈希比对，不同才上传到 `~/.mutagen/agents/<版本>/`。
- **cagod 与监管进程之间**：cagod 每次启动机器前，把每个同步挂载的设置（宿主目录、机器内路径、读写、忽略规则）写进 `sync/`；监管进程把各自的状态也写在那里。启动机器要等所有同步挂载第一次同步完成才返回，免得命令在空目录里运行；超过 5 分钟毫无进展（例如连不上机器）则启动失败。
- **方式**：可写的挂载用双向安全模式，两边都改过的文件不覆盖任何一方，记为冲突。只读的挂载用单向镜像，机器里的修改会被还原。默认忽略依赖和构建目录（`node_modules`、`.venv`、`target` 等），两边各自保留一份。
- **以宿主为准**：新建同步时先清空机器里的副本，再从宿主复制。同步设置改变、恢复快照（快照不包含挂载，回滚后的旧副本不能反过来覆盖宿主）时都重新开始同步。平时重启机器则接着原来的同步，机器停止期间两边的修改都会保留。
- **停止**：监管进程收到停止信号后，先让同步再跑一轮并保存状态（最多 10 秒），再交给 hostagent 关机，所以停机前刚做的修改不会丢。
- **监听**：Linux 版 Mutagen 只能定期全量扫描，递归监听在 SSPL 许可的部分里。Cago 的 Mutagen 副本加了自己的 inotify 递归监听（每个目录一个监听，被忽略的目录不加），据此只重新扫描发生变化的路径。新出现的目录（新建或移入）要等它和其中所有子目录都加上监听后才上报，所以上报之后在里面发生的变化不会漏掉，上报之前已有的内容由随后的重新扫描看到。实测 20 万个文件时，空闲 CPU 从 1.2 个核降到 1%，单个改动 2–3 秒到达另一边；剩下的延迟来自每轮同步都要传送、比对完整的文件清单，与文件总数成正比。机器里需要足够的 inotify 监听数，镜像已经调高了 `fs.inotify.max_user_watches`。
- **查看**：`cago sync <机器>` 显示每个同步挂载的状态、冲突和无法同步的路径。
- **CI**：和 Lima 一样，被改过的 Mutagen 包（以 "(Cago)" 标注）列在 `.github/workflows/ci.yml` 里单独测试。

## 6. 数据与配置

### 配置目录与存储目录

**配置目录**在每个平台上都是 `~/.cago`（Windows 上是 `C:\Users\<用户名>\.cago`），和 `~/.ssh`、`~/.claude` 一样。环境变量 `CAGO_HOME` 可以改用别的配置目录，那就是另一个安装实例（测试就靠它和日常使用隔开）。

**存储目录**放占地方的东西：镜像的下载缓存和机器的虚拟磁盘，动辄几十 GB。默认就是配置目录；全局设置里的 `storage` 可以把它放到别的盘。

```
<配置目录>/
├─ settings.yaml                    全局设置（没有这个文件就是默认值）
├─ machines/<名称>/machine.yaml     机器的配置
├─ machines/<名称>/snapshot-notes.json  快照的备注（见 §7"快照、运行时长与磁盘占用"）
├─ identities/<名称>/identity.yaml  身份的配置
├─ templates/<名称>.yaml            用户的模板
└─ tools/<名称>.yaml                用户自定义或覆盖的工具

<存储目录>/（默认即配置目录）
├─ images/                          镜像的下载缓存（LIMA_CACHE_HOME）
└─ lima/                            机器的虚拟磁盘和运行状态（LIMA_HOME，内部使用，用户不应直接操作）
```

- **搬迁存储目录**：`cago storage move <目录>` 在所有机器都停止时，把 `images/` 和 `lima/` 搬到新目录（同一个盘上直接改名，跨盘则复制后删除原处），再写入 `settings.yaml` 的 `storage`。cagod 不用重启：Lima 每次都重新读取 `LIMA_HOME`。机器目录是自包含的（Lima 把镜像转换成独立的磁盘文件，不引用外部的底层镜像），整体搬走即可。配置文件原地不动，所以安装实例和它的机密都不受影响。API 是 `MoveStorage`，界面的全局设置页也用它（有机器在运行时报 `machines-running`，列出要停止的机器）。目标就是当前存储目录时报 `storage-same`，在它里面时报 `storage-inside`（`storage`、`target`），目标里已有 `lima` 或 `images` 时报 `storage-occupied`（`occupied` 是已有的那个，界面搬迁前的预检也报这个代码），不覆盖：按字面判断（Windows 不区分大小写），Lima 适配层搬迁前再按符号链接和 junction 解析后判断一次，规则在领域层的 `CheckStorageMove`，界面搬迁前的确认也用它。解析用 `internal/realpath` 的 `Resolve`：Go 1.23 起 Windows 上的 `filepath.EvalSymlinks` 不再跟随 junction，所以 Windows 上改为打开路径后用 `GetFinalPathNameByHandle` 取最终路径，其他平台仍用 `filepath.EvalSymlinks`。
- **读写全局设置**：API 的 `GetSettings` 返回 `settings.yaml` 和当前的存储目录（没设 `storage` 时就是配置目录）；`ApplySettings` 用一份 `settings.yaml` 替换全局设置，和机器、身份的配置一样整份交换，提交的文本原样保存（见"配置文件"）。`ApplySettings` 不能改 `storage`：它必须是当前的存储目录（或不写），否则报 `storage-change`（字段 `storage`），因为换位置要连同里面的东西一起搬，只能经 `MoveStorage`。镜像站地址无效时报 `image-mirror`，字段路径如 `imageMirrors[1]`。cagod 串行处理对 `settings.yaml` 的修改，搬迁期间保存的设置不会被搬迁覆盖。命令行的 `cago settings show` 原样打印 `GetSettings` 的 `settings.yaml`，再以 YAML 注释的形式给出生效的存放位置（`storage_dir`），输出仍是一份合法的设置文件；`cago settings edit` 和 `cago edit` 一样在编辑器里打开它（临时文件名 `cago-settings-*.yaml`），保存时经 `ApplySettings` 校验并带上读到的版本，被拒绝时保留编辑过的文件并按原因代码说明（改了 `storage` 时另外提示用 `cago storage move`）。cagod 没有这个 RPC（`Unimplemented`，M1 的 cagod）时，命令行提示 cagod 版本过旧以及如何重启它，所有命令都如此。

### 安装实例的命名空间

一个配置目录就是一个安装实例（见术语表）。所有在宿主上全局可见的名字都由它的命名空间派生，所以不同配置目录下的 Cago 互不可见：

- 默认配置目录（`~/.cago`）的命名空间是 `cago`；
- 其他配置目录是 `cago-` 加上该目录路径 SHA-256 的前 8 个十六进制字符（Windows 上路径不区分大小写）。

存储目录不影响命名空间：搬迁存储目录不会让机密失效。

由命名空间派生的有：cagod 的端点（见下表），以及系统凭据存储中机密的服务名（Windows 凭据管理器里显示为 `<命名空间>:<来源>/<所属>/<名称>`）。

### cagod 的本地端点

| 平台 | 端点 | 访问控制 |
|---|---|---|
| Windows | 命名管道 `\\.\pipe\<命名空间>-<用户名>` | 受保护的 DACL，只授权当前用户的 SID；拒绝远程客户端 |
| macOS | `<配置目录>/cagod.sock` | socket 所在目录 `0700`，socket 文件 `0600` |
| Linux | `$XDG_RUNTIME_DIR/<命名空间>/cagod.sock`（没有时放在配置目录） | 同上 |

同一个端点只能有一个 `cagod` 在监听。

### cagod 的后台启动

命令行连不上当前安装实例的 cagod 时，自动在后台启动它（`cago` 旁边的 `cagod`），最多等 30 秒直到它应答，再执行原来的命令。界面启动时走同一份代码（`internal/client` 的 `Ensure`，见 §2），启动的是 `cago-ui` 旁边的 `cagod`：

- 新的 cagod 继承命令行的环境（包括 `CAGO_HOME`），所以只属于当前配置目录，监听的也是同一个端点。
- 它脱离命令行运行，不随命令行退出：Windows 上用自己的、没有窗口的控制台（`CREATE_NO_WINDOW`），自成进程组，能脱离命令行所在的作业对象时就脱离；其他系统上自成会话。工作目录是配置目录，不占用用户的当前目录。
- Windows 上必须有控制台，不能完全不带（`DETACHED_PROCESS`）：Lima 把监管进程放在单独的进程组里启动，平滑停止机器时向这个进程组发 Ctrl+Break，而 Ctrl+Break 只能送到和发送方共用控制台的进程。监管进程继承 cagod 的控制台，所以收得到。
- 输出追加到 `<配置目录>/cagod.log`。启动失败、启动中退出或超时，命令行报告原因和这个日志的位置。
- 开始监听后，cagod 把自己的进程号写进 `<配置目录>/cagod.pid`，正常退出时删除（端到端测试据此清理）。
- 两个命令同时启动 cagod 时，后启动的那个因端点已被占用而退出，两个命令都连到先启动的那个。
- 命令行连接时用 `GetVersion` 判断 cagod 是否在运行，顺便比对版本：cagod 的版本和 `cago` 不一致时（比如升级后旧的 cagod 还在运行），在标准错误上打印警告，提示结束 `cagod.pid` 里记录的进程来重启 cagod，命令照常执行。

随登录启动的系统注册（计划任务、systemd 用户服务）留给安装包阶段。

### 宿主信息

"跟随宿主"的语言和时区，在 `cagod` 启动时检测一次。Windows 上读取 `GetUserDefaultLocaleName` 和注册表里的 `TimeZoneKeyName`，再按 Unicode CLDR 的 `windowsZones.xml` 转成 IANA 时区名（映射表由 `hack/gen-windowszones` 生成）；其他平台读取 `LC_ALL`/`LANG`、`TZ` 和 `/etc/localtime`。检测不到时保持未解析，机器使用镜像的默认值。

### 宿主检查（`cago doctor`）

宿主检查逐项确认宿主能否运行机器。每一项是 `internal/platform` 里一个注入探测器的纯函数，结果是"通过、警告或失败"之一，带一个稳定的原因代码（如 `qemu/too-old`，领域层的 `domain.HostCheckReason` 常量）、消息需要的值和修复命令；命令行按原因代码生成中英文文案，修复命令不翻译，不认识的新代码原样显示。应用层的用例经宿主接口取得结果，API 是 `CheckHost`。`cago doctor` 逐项打印，有失败项时以非零状态退出；cagod 启动时也运行同一套检查并记进日志。机器因某项检查失败而不能启动时（目前只有 Cago 自带的 QEMU），错误带上这一项（`app.HostCheckError`，API 的原因代码 `host-check`），命令行用同样的文案说明，并提示运行 `cago doctor`。同样，没有 Secret Service 时（连不上 D-Bus 会话总线，或总线上没有它），读写机密的操作报 `app.SecretStoreError`，带上 Secret Service 检查对应的结果（API 的原因代码 `secret-store`），命令行说明凭据存储无法访问的原因，并提示运行 `cago doctor`。

| 宿主 | 检查项 |
|---|---|
| Linux | QEMU：`qemu-system-<架构>` 是否存在、版本是否不低于 7.2（Cago 的网络栈用 `-netdev stream`，见第 8 节）；不满足时给出常见发行版的安装命令 |
| Linux | KVM：当前用户能否以读写方式打开 `/dev/kvm`（和 QEMU 一样）。没有权限时失败，修复命令是把自己加进 kvm 组，并说明要重新登录才生效；设备不存在时失败，说明要在固件里开启硬件虚拟化、加载 KVM 模块 |
| Linux | virtiofsd：Cago 自带的 virtiofsd 能否启动沙箱，复用后端选择时的同一个探测（`runtime/lima` 的 `ProbeVirtiofsd`，由 cagod 经 `Host.WithVirtiofsdProbe` 注入，平台层不依赖适配层）。不能时只是警告：挂载改用较慢的 SSHFS。AppArmor 禁止普通程序创建用户命名空间时（`/proc/sys/kernel/apparmor_restrict_unprivileged_userns` 为 1），修复命令是 `sudo cago setup`，并提示运行后重启 cagod，因为后端只在 cagod 启动时选择 |
| Linux | Secret Service：D-Bus 会话总线上是否有 `org.freedesktop.secrets`（正在运行或可按需启动）。只询问总线，不碰任何密钥环，所以不会弹出解锁提示。没有时失败（不退回明文存储，ADR-0007）：连不上会话总线时说明没有桌面的服务器怎么启用，没有服务时给出安装 GNOME Keyring 的命令 |
| Linux | ping：`net.ipv4.ping_group_range` 是否包含当前用户的某个组（有效组和附加组），机器里的 ping 由宿主以 ICMP 数据报套接字发出，需要这一项（第 8 节）。不包含时只是警告（其他功能不受影响），修复命令写入 `/etc/sysctl.d/90-cago-ping.conf`，像 systemd 的默认设置那样允许所有组；读不出时也是警告 |
| Windows | Windows 虚拟机监控程序平台（WHPX）：像 QEMU 一样经它的 API（`WinHvPlatform.dll`）探测，不需要管理员权限。没有这个 API 说明功能没启用，给出启用命令并说明要重启；API 在但虚拟机监控程序没运行，说明还没重启、启动时关闭了虚拟机监控程序（`hypervisorlaunchtype`），或固件里关闭了虚拟化<br>Cago 自带的 QEMU：`qemu/` 里有 `qemu-system-x86_64.exe`、`qemu-img.exe` 和固件 `share/edk2-x86_64-code.fd`；缺少时说明重新下载发布包或运行 `go run ./hack/build`。只在后端使用自带的 QEMU 时检查（`Host.WithCagosQEMU`），失败时机器也不会启动（见第 4 节） |
| macOS | 暂无 |

### 配置文件

- 所有配置都是人能读懂的 YAML，带 `apiVersion: cago/v1` 和 `kind`（`Machine`、`Identity`、`Template`、`Tool`、`Settings`）。格式变更时必须提供自动迁移。不用 `cago.dev/v1` 这种域名形式，因为项目并不拥有对应的域名。
- 读取时拒绝未知字段，错误里指出字段路径（如 `egress.proxy`）或行号。YAML 里的 Windows 路径用正斜杠写（`D:/code/app`），免去转义。
- `cago/v1` 内新增的可选字段不升级 `apiVersion`：没写这个字段的旧文件照常读取，但降级后，旧版 cagod 读不了写了它的文件（拒绝未知字段）。目前有：身份的 `description`（说明，例如"公司账号"，显示在身份列表里）。
- 用户可以直接编辑这些文件，也可以用 `cago edit <机器>`；保存和加载时都会校验。
- **文件以用户写的为准，默认值不写进文件。** 机器、身份和全局设置的文件是唯一的来源：`internal/store` 读文件时解析并补上默认值（得到完整的 `domain` 值），写文件时不从 `domain` 值整份生成，所以默认值变了，没写这一项的机器也跟着变。解析时做的规范化（路径分隔符、大小写等）只作用于读出的值，不回写文件。三种写法：
  - **按文本保存**：用 YAML 提交的配置（`Apply*`，`cago edit`、`cago settings edit`、界面的 YAML 标签都走这里；带 `yaml` 的 `CreateMachine`、`CreateIdentity`）校验通过后原样写入，只把行尾统一成 `\n`、保证结尾有换行；注释、键的顺序、引号、没写的项都保留。`Get*Config`、`GetSettings` 返回的也是文件原文（没有 `settings.yaml` 时只有文件头）。
  - **在原文上就地改**：程序化的修改（声明、删除机密名称，`cago storage move`，界面表单的保存，见 §10）用 `config.EditMachine`、`EditIdentity`、`EditSettings` 写进原文：以原文为底，只替换值变了的键（同一行的值就地替换，保留行尾注释）、删除被去掉的键（连同紧挨在它上面的注释行）、在所在映射的末尾追加新键；原文没写而默认值以外变了的项，只写变了的部分。没改动的键连同注释、顺序、引号原样保留；值没变时输出与原文逐字节相同，版本不变。**限制**：序列（挂载、端口转发、工具、脚本等）按位置对应，某一项变了就整项替换（这一项按 Cago 的格式重写，它上面的注释行保留、项内的注释丢失），删除中间的一项会让其后各项按位置逐项替换；单行的流式写法（`{...}`、`[...]`）改后仍是单行流式。
  - **新建只写给出的字段**：名称、模板里写了的字段（按模板文件的原文，去掉 `description`，`kind` 改成 `Machine`）、命令行或向导里填了的字段；不写默认值。
  - 这是 cagod 内部的存储行为，协议不变：新客户端和旧 cagod 之间、旧客户端和新 cagod 之间照常工作（旧 cagod 仍整份重写，`Get*Config` 返回的仍是它格式化过的文本）。已有的文件不迁移。
- 机密不写进 YAML，YAML 里只保存对系统凭据存储的引用：Windows 凭据管理器、macOS 钥匙串、Linux Secret Service。代理地址里的密码也是机密。Linux 上没有 Secret Service（例如没有桌面的服务器）时直接报错，并说明如何启用，不退回明文存储（ADR-0007、ADR-0016）。
- 模板包含机器的全部配置，但只记录"建议绑定的身份名称"，不包含身份的内容；可以导出、导入为单个 YAML 文件。从模板创建机器时复制它的配置，之后两者互不影响。
- 内置工具和内置模板（作为示例）随 Cago 版本一起发布，放在 `internal/builtin/`。用户自定义的和覆盖的保存在配置目录里，升级时不会被覆盖。
- **读取模板的完整配置**：`GetTemplateConfig` 按名称返回生效的那份模板（用户的模板与内置的同名时是用户的，与 `ListTemplates` 一致），以 YAML 给出模板文件的原样内容，并标出是否内置。模板没写的字段不填默认值，所以客户端能区分"模板规定的"和"默认的"。模板不存在时返回 `not-found`。模板没有版本：API 不修改模板。
- **说明（`description`）的双语格式**：工具和模板的 `description` 写成一段文字，或写成 `{en: ..., zh: ...}`（`en` 必填）。内置的都写两种语言（测试检查）；用户文件只写一段时，不管是哪种语言，都当作英文那一份（`domain.Description` 的 `English`）。导出时没有中文就写成一段文字。API 两种语言都返回：`description` 是英文（或用户文件里唯一的那段），`description_zh` 是中文，没有时为空；cagod 不知道客户端的语言，所以不按语言挑选。命令行和界面按自己的语言显示，中文界面在没有中文说明时显示 `description`。`GetTemplateConfig` 返回的模板文件里，说明也是这个格式。旧版 cagod 读不了写成 `{en, zh}` 的用户文件（读取是严格模式）。

### 配置的版本

界面、命令行可能同时修改同一份配置，后保存的一方不能悄悄覆盖先保存的。

- **什么有版本**：机器的 `machine.yaml`、身份的 `identity.yaml` 和全局的 `settings.yaml`。版本是文件内容的哈希（存储层 `internal/store` 计算），所以手工编辑文件也会改变它；`settings.yaml` 不存在时也有版本（空内容的）。对调用方来说版本是不透明的字符串，只能比较是否相等。
- **读时带出**：`GetMachineConfig`、`GetIdentityConfig`、`GetSettings` 的响应里有 `version`。
- **写时带回**：`Apply*` 的请求带上读到的 `version`。cagod 在同一把锁里比较当前版本并写入（每台机器、每个身份、全局设置各一把；`SetSecret`、`DeleteSecret` 会改配置里的机密名称，也走同一把锁），不一致就拒绝，gRPC 状态 `ABORTED`，原因代码 `config-changed`，metadata 里有 `kind`（`machine`、`identity`、`settings`）和 `name`。两个带同一版本的并发保存只有一个成功。请求不带版本（空字符串）就不检查，和有版本之前一样。
- **响应里带新版本**：凡是改了配置的响应都带回改后的 `version`，调用方用它做下一次保存，不必再读一次：`Apply*` 的响应；`SetSecret`、`DeleteSecret` 的响应还带回改后的机密名称列表（`secrets`），编辑中的界面据此更新自己持有的版本和名称（代理密码不改配置，两者都为空）；`CreateMachine`、`CreateIdentity` 的响应带回新配置的版本（两种用法都带，见 §7"新建"）。以后新增的、会改配置的 RPC 同样在响应里带回 `version`。
- **读不加锁**：写入是整体写临时文件再改名覆盖（`internal/atomicfile`），读到的总是完整的某一版。锁只覆盖写入：持有机器锁的用例还要读配置，锁不可重入；编辑器、杀毒软件、索引服务这类外部读取方也不受锁约束。Windows 上文件被别的句柄打开时改名覆盖会失败（`ERROR_ACCESS_DENIED`，Go 和多数程序打开文件不带 `FILE_SHARE_DELETE`），改名的那一刻打开也会失败（`ERROR_SHARING_VIOLATION`），所以写和读遇到这两种错误时都短暂重试（总共约 1 秒），用尽后照常报错。改名覆盖也不是原子的：负载高时，有一瞬间目录里只剩临时文件，打开报文件不存在（`ERROR_FILE_NOT_FOUND`）；所以读到"不存在"时，如果旁边有写入用的临时文件，也按上面那样重试，没有临时文件才当作文件不存在，立即返回。监管进程读的出站设置和同步设置、界面的 `ui.yaml` 也这样写和读。Lima 的 `lima.yaml` 这样写，但 Lima 的 `store.Inspect` 读它时不重试，所以 Lima 适配层用一把进程内的读写锁：改名时持写锁，调用 `store.Inspect` 时持读锁，只包住这两个调用，在机器锁之后取。
- **旧版 cagod**：响应里没有版本（空字符串），视为不支持检查；客户端照常保存（不带版本）。
- **谁带版本**：`cago edit`、`cago edit --identity` 和 `cago settings edit` 带上读到的版本，冲突时保留编辑过的文件、说明原因，不保存；界面的机器设置编辑和全局设置的镜像站带上读到的版本（以后的身份编辑也要带）。

### 错误的原因代码

API 的每个错误都带 `google.rpc.ErrorInfo`：稳定的原因代码，加上 metadata（文案需要的值、字段路径 `field`）。客户端只按原因代码和 metadata 生成文案（§9），不解析英文原文。

- **谁来归类**：应用层的错误（机器状态、机密、宿主检查等）由服务层 `internal/server` 归类；配置和领域值的错误由 `config.Reason` 归类、`config.FieldOf` 给出字段路径。界面在发送前自己校验配置时（表单转 YAML、工具选择）也用这两个函数，所以本地的错误和 cagod 的原因代码、文案一致；没有原因代码的才是界面自己的 `invalid-config`。
- **配置和值的原因代码**（`InvalidArgument`）：名称是 `machine-name/…`、`identity-name/…`、`snapshot-name/…`（`empty`、`invalid-char`、`must-start-with-letter`、`ends-with-hyphen`、`too-long`，机器还有 `reserved`），以及 `tool-name`、`template-name`、`env-name`，metadata 的 `input`（环境变量是 `name`）是写的值；`proxy/…`（地址的各种问题和 `password-in-file`，不带输入，因为可能有密码）、`egress/unknown-mode`、`egress/proxy-not-allowed`、`egress/proxy-required`；`guest-path/…`、`host-path/…`；`mount/duplicate`、`mount/overlapping`、`sync-mount`、`env-conflict`；`locale/language`、`locale/timezone`、`size`、`port`、`port-forward-conflict`（`port`、`other-field`）；`resources/cpus`、`resources/memory`、`resources/disk`（`minimum`）、`resources/disk-shrink`（`from`、`to`）；`tool-entry`（工具条目的写法）、`tool-duplicate`、`unknown-tool`、`tool-version`（`available`）、`tool-update`、`tool-definition`；`image`、`idle-stop`、`image-mirror`、`storage-change`、`storage-same`、`storage-inside`、`storage-occupied`；`description`（双语说明的写法）、`control-char`（见下）、`ssh-exclusive`；`yaml-exclusive`、`config-header`、`config-syntax`。
- **字段路径**：解析阶段的错误按出错的字段；组合校验的错误按机器配置里的位置：挂载冲突是 `mounts[i]`（metadata 的 `target`、`other` 是两个挂载的目标，`other-layer` 说明另一方在 `machine` 还是 `identity`，在同一份配置里时有 `other-field`；涉及身份时 `identity` 是身份的名称，两方只有一方是机器的时，`target` 是机器的那个），同步覆盖主目录是 `mounts[i]`（`layer`），环境变量与机密同名是 `secrets[i]`（`layer`），端口转发冲突是 `portForwards[i]`（`port` 是冲突的宿主端口，`other-field` 是另一条），工具的问题是 `tools[i]`。错误只涉及身份的挂载时（启动时才发现），没有字段路径，由 `identity` 说明。单独保存身份时，路径是 identity.yaml 里的。
- **绑定的身份不存在**：仍是 `not-found`，字段 `identity`（旧客户端据此识别），metadata 的 `identity` 是身份名，文案说"身份 X 不存在"。
- **其他东西不存在**：`not-found` 的 metadata 带 `kind`（`machine`、`identity`、`snapshot`、`template`、`tool`、`secret`）和 `name`，文案按种类说（"机器 X 不存在"、"快照 X 不存在"）。旧 cagod 不带 `kind`、或种类客户端不认识时，文案用用户给的名称（"X 不存在"）。
- **兼容**：新增或细分原因代码不改 gRPC 状态码。客户端不认识的代码（来自更新的 cagod），以及旧 cagod 的笼统代码（如 `resources`），退回"配置无效"加英文原文；旧 cagod 不带 `input` 时，名称的文案用用户给的名称。
- **说明和显示名里的控制字符**：身份的 `description`、机器的 `displayName` 不能含换行、制表符、其他 C0/C1 控制字符、DEL、U+2028/2029、零宽字符和双向控制字符，否则表格和列表会被打乱。**保存时拒绝**（`control-char`，字段路径是这个字段；修改配置时只查改过的值），**读取时容忍**：已有文件照常读，API 返回列表和摘要时把这些字符换成空格（`internal/controlchar` 的 `ToSpaces`，命令行的表格同样处理），模板和用户工具的说明（两种语言）也这样显示，它们没有保存入口。完整的 YAML（`Get*Config`）原样返回。

### 快捷设置（ADR-0015）

快捷设置是为了让用户配置得快，在代码里只负责翻译成通用机制，没有自己的执行路径：

| 快捷设置 | 翻译成 |
|---|---|
| 工具（`tools`） | 每个工具一个初始化脚本；打开开机更新的，再加一个启动脚本 |
| 身份的 git 用户名和邮箱（`git.userName`、`git.email`） | 身份的一个初始化脚本：`git config --global user.name/user.email` |
| 区域设置选择需要特殊字体的语言（如 `zh_CN.UTF-8`） | 选中 `cjk-fonts` 工具 |

## 7. 核心行为约定

### 命令行（ADR-0011）

- `cago <机器>`：进入机器的 shell。
- `cago <机器> <命令...>`：在机器里执行任意命令，例如 `cago work claude`。
- `cago run <机器> -- <命令...>`：没有歧义的完整写法，供脚本使用。
- 子命令优先；机器名不能用保留字。名称不区分大小写，统一存为小写，只能包含 `[a-z0-9-]`，以字母开头。
- 退出码、标准输入输出、TTY 原样透传。

### 事件流

- 应用层发布机器的状态变化（创建、启动中、运行中、停止中、已停止、删除；操作失败时报告机器所处的状态和原因：`machine_state` 的 `error` 是英文原文，`reason` 和 `metadata` 与这次操作的 RPC 错误的原因代码、metadata 相同，所以从命令行发起的启动失败，界面也能按自己的语言说明；旧版 cagod 只有 `error`）、启动进度、端口变化和同步状态，订阅时可以只看一台机器（`Service.Subscribe`）。
- 配置和快照的变化也是事件：机器的配置被保存（`config_changed`，带新版本，见"配置的版本"；包括 `SetSecret`、`DeleteSecret` 改了机密名称；新建和删除仍是状态事件）；快照被创建、恢复、删除（`snapshot_changed`，带所属机器）；身份被新建、修改、删除（`identity_changed`，带新版本，删除时为空）。身份事件的 `machine` 为空，只订阅一台机器时收不到。客户端忽略不认识的事件种类；服务层把应用层的事件转成 API 时，不认识的种类不发送（不会被当成机器状态），由测试检查每种事件都有对应的转换。API 是服务端流式 RPC `WatchEvents`：订阅就绪后先发出响应头，调用方等到响应头再操作，就不会漏掉这次操作引起的事件。
- 发布从不等待订阅者：每个订阅者最多积压 64 个事件，再多就丢弃最旧的，下一个读到的事件带上丢弃的个数（`dropped`）。订阅者断开即退订，不留协程。
- 启动进度（`StartProgress`）：启动机器时依次经过下载镜像（字节进度）、开机、执行初始化脚本、首次同步（文件进度），不需要的步骤跳过（镜像只下载一次，只有同步挂载的机器才同步）。运行时在 `Start` 里通过回调上报，应用层作为事件发布。Lima 适配层的映射（`lima` 包里的 `startTracker`）：Lima 下载镜像的字节数是下载镜像，下载完成即进入开机；hostagent 的任何事件都表示开机中；hostagent 最后一项启动条件等的是启动脚本（其中执行初始化脚本），它开始等待即进入执行初始化脚本；同步挂载等待首次同步时，各挂载的文件数相加。下载每增加 1% 才上报一次。
- 端口变化和同步状态：cagod 运行期间一直关注运行中的机器（`Service.WatchMachines` 调用运行时的 `Watch`），把变化作为事件发布。端口事件（`port_changed`）的内容与 `cago ports` 的一行一致：协议、机器内地址、宿主上的实际地址、转发失败时的错误，以及是否已撤销；同步事件（`mount_sync`）的内容与 `cago sync` 的一个挂载一致。Lima 适配层每 0.5 秒查看一次实例目录：从上次读到的位置接着读 hostagent 的事件日志（`ha.stdout.log`，与 `cago ports` 回放的是同一份），把端口转发的建立、失败、撤销各报告一次；读监管进程写在 `sync/` 里的同步状态，只报告变了的挂载。hostagent 的进程号变了就是新的一次开机，从日志开头重新读；cagod 重启后，运行中机器现有的端口和同步状态也会报告一遍。同步状态只有进度在变时（首次同步复制大量文件），应用层对每个挂载每秒最多发布一次，发布的是最新的进度；其他变化立即发布。命令行目前不显示这两类事件。
- 命令行的 `cago start`、`cago stop` 订阅事件流并显示状态变化和启动进度：标准输出是终端时，进度在同一行原地刷新，带字节数或文件数；不是终端时只在进入新步骤时打印一行，不输出控制字符。启动失败时，命令行等 cagod 报告机器所处的状态（它排在已有进度之后，最多等 2 秒），然后打印失败的步骤，原因输出到标准错误。cagod 不支持事件流（旧版本）时只显示结果。

### 执行命令

- 机器没在运行时自动启动并显示进度；命令结束后机器继续运行。命令行先查机器的状态（`ListMachines`），没在运行就像 `cago start` 一样订阅事件流并启动它，但进度写到标准错误，标准输出只留给命令自己（重定向和管道不受影响）：标准错误是终端时原地刷新，否则每步一行；启动失败时停在出错的那一步，原因也写到标准错误。机器已经在运行时不输出任何进度。cagod 列不出这台机器时交给 `Exec`，由它报错。可以选择开启"空闲自动停止"，默认关闭。
- 工作目录按顺序确定：宿主的当前目录位于某个挂载内，就进入机器里的对应位置；否则进入配置的 `workdir`；都没有就进入家目录。
- **终端**：命令行在标准输入和标准输出**都是终端**时才给命令分配伪终端（`cago m cmd | grep` 不分配，管道里不会混入 `\r` 和颜色码）；分配了伪终端时，命令的错误输出和普通输出合并在一起，这是终端本身的特性。命令行把自己的 `TERM`（没有时由 cagod 用 `xterm-256color`）和初始尺寸（Windows 上从标准输出的控制台句柄取，标准输入的句柄没有尺寸）放进 `ExecStart`，之后尺寸一变就发 resize：Linux、macOS 收 `SIGWINCH`，Windows 每 0.2 秒查一次（控制台的尺寸变化只作为输入事件报告，读它会抢走命令的输入）。界面的终端面板走同一条 `Exec`，终端类型是 `xterm-256color`，xterm.js 的尺寸变化作为 resize 帧转过来。
- **运行时怎么执行**（`lima` 适配层的 `runSession`）：不调用外部的 ssh 程序（cagod 自己没有终端可给它，OpenSSH 也就不分配伪终端），而是用 Go 的 SSH 库（`golang.org/x/crypto/ssh`）以 Lima 的用户密钥连机器的本机端口：需要终端时申请伪终端（`pty-req`，带终端类型和尺寸），之后把尺寸变化作为 `window-change` 转进去；不需要终端时照常传标准输入输出，标准输入结束时关闭会话的输入。尺寸缺失或为 0 时用 80×24，超过 4096 的截到 4096，变化里为 0 的尺寸（例如隐藏的面板）忽略。服务层的尺寸变化只保留最新的一个、不阻塞投递：标准输入另有缓冲（最多 256 条消息），命令不读输入时 resize 照样送达；机器自动启动期间的变化在会话建立时取最新值。请求的 ctx 取消（客户端走了、界面关了标签页）时关闭 SSH 连接，机器里的会话随之结束。注入机密（`injectSecrets`）走同一条路径。Mutagen 同步（`SSHCommand`）仍调用外部 ssh。
- **主机密钥**：连接只认 Lima 在机器首次开机时固定的主机密钥（实例目录的 `ssh.known_hosts`，`sshutil.ReadPinnedHostKey`）。机器停掉后它的本机端口可能被别的进程占用，而注入机密会把值发过去，所以密钥不符时不发送任何内容，报 `host-key-mismatch`（metadata 的 `machine`、`presented`、`pinned` 是两把密钥的指纹）；还没有固定的密钥时同样拒绝（Lima 在机器算作开机完成之前就固定了，正常不会遇到）。
- **退出码**：命令正常退出时原样透传；被信号杀死时是 128 加信号编号（和 shell 一样）。连不上机器或登录失败是 `machine-unreachable`（`machine`、`error`），会话没有退出码就断开（例如机器被停）是 `session-lost`（`machine`），命令行都报中英文的错误并以 1 退出，界面的终端显示同样的文案。不再有 ssh 程序的 255 被当成命令的退出码。
- 机器里的默认用户是 `cago`，家目录是 `/home/cago`（ADR-0009）。

### 镜像与工具（ADR-0006、ADR-0014）

- 机器的 `image` 是 `golden`（默认）或 `minimal`。`tools` 在默认工具之上追加，或改变其版本（`- bun`、`- node: 22`）；`defaultTools: false` 去掉默认工具。
- 工具可以声明依赖（`requires`），选中它时依赖自动加入，并排在它前面安装。依赖的版本冲突时，用户明确指定的版本优先。
- 工具可以提供更新脚本。用户对某个工具打开开机更新后，它作为启动脚本在每次开机时运行。默认关闭。
- 内置工具在 `internal/builtin/tools/`；用户自定义的放在配置目录的 `tools/`，同名时用户的优先。
  - 默认：`build-tools`、`cjk-fonts`、`curl`、`git`、`jq`、`node`（Node.js 官方发布，默认 24，可选 22；npm 的全局目录在 `~/.npm-global`，因此全局安装不需要 root，装好的程序也能自我更新）、`ripgrep`、`unzip`。
  - 可选：`bun`、`uv`，以及 AI 编程工具 `claude-code`、`codex`、`gemini-cli`、`opencode`、`pi`（依赖 `node`）。
- 启动机器时，每个工具生成一个初始化脚本（`export VERSION=...` 加上工具的脚本），排在区域设置之后、用户的初始化脚本之前。脚本开头检查是否已经满足，满足就退出。版本改变时脚本内容随之改变，于是再执行一次，替换旧版本。
- **实际安装的工具**在机器启动时算出（`domain.ResolveMachineTools`）：先把跟随宿主的语言换成 cagod 检测到的宿主语言，再按默认工具（按名称）、明确选择的、区域设置带上的顺序加入，每个工具前面先装它的依赖。每个工具记下全部来源（明确选择、默认、依赖、区域设置，可以有多个，例如 node 同时是默认和依赖），按这个顺序排列，第一个是主来源。`GetMachineTools` 用同样的算法返回单台机器的结果（不放进 `ListMachines`）；算不出来（例如选了已删除的用户工具）时返回带原因代码的错误，界面的机器详情照常显示其余部分。保存时的校验不换宿主语言。`ResolveTools` 保留原来的签名，`hack/toolscripts` 用它生成黄金镜像的脚本。
- **已预装**：内置的默认工具的默认版本预装在黄金镜像里（`ToolDefinition.Preinstalled`）；用户定义的、或覆盖了内置定义的工具不算，即使是默认工具，因为镜像是用内置定义构建的。`ToolSummary.preinstalled` 说的是黄金镜像，与某台机器用哪种镜像无关。
- 离线出口的机器，如果有需要联网、而镜像里没有的工具（黄金镜像只含内置默认工具的默认版本），或者打开了开机更新，启动时就报错。
- 两种镜像都由 `.github/workflows/images.yml` 在 CI 里构建：用 virt-customize 从 Debian 官方 genericcloud 镜像改装，不开机（`images/debian13/build.sh`）。每周一次，以带上安全更新；发布为 GitHub Release `image-debian13-YYYYMMDD`。最小镜像加上 Cago 自己需要的东西（`rsync`、`sshfs`、调高的 inotify 监听数，关掉 apt 的定时任务）；黄金镜像再执行默认工具的安装脚本。Cago 使用的版本和 sha512 写在 `internal/images`，换版本需要一次提交。用 `from_run` 可以发布之前某次运行已经构建好的镜像，不用重新构建。
- **下载源**：默认只从 GitHub Release 下载。用户可以在全局设置里列出自己的镜像站（`imageMirrors`，每个是一个基础地址，其下的路径与 Release 相同：`<镜像站>/image-debian13-YYYYMMDD/<文件名>`），它们排在 GitHub 之前依次尝试。不管从哪里下载，内容都要符合写死的 sha512，所以镜像站无法篡改镜像。Cago 不内置任何第三方加速服务。
- **清理旧镜像**：机器创建时会把镜像复制到自己的目录里，之后不再需要下载缓存。cagod 每次启动时，从下载缓存（存储目录的 `images/`）中删除新机器用不到的镜像：只保留当前版本的两种镜像，以及它们在当前镜像站上的地址。正在下载的镜像持有锁，删除会等它完成。

### 身份与机器的合并

- 一台机器最多绑定一个身份；新建机器默认不绑定（ADR-0007）。
- 身份包含：挂载、环境变量（含机密）、SSH 密钥、git 的用户名和邮箱（快捷设置，见上）、初始化脚本和启动脚本。软件的配置目录（例如 `~/.claude`、`~/.config/gh`）由用户按需挂载，Cago 不预设（ADR-0015）。
- 环境变量：同名时机器的覆盖身份的。
- 挂载：两边的挂载合在一起；挂载目标相同时，机器的优先。
- 脚本：先执行身份的，再执行机器的。初始化脚本只在创建后执行一次，启动脚本每次启动都执行；默认以 `cago` 用户运行，可以单独设为以 root 运行。
- 多台机器共用一个身份时，它的挂载目录实时共享读写；也可以设为只读。
- SSH 私钥默认通过 ssh-agent 转发使用，不以文件形式进入机器；用户也可以自己挂载 `~/.ssh`，Cago 不阻止（ADR-0007）。
  - 实现（`internal/sshagent`）：身份的 `ssh.keys` 由监管进程读进内存，作为这台机器专属的 ssh-agent 提供（暂不支持带口令的私钥，提示改用 `ssh.hostAgent`）。`ssh.hostAgent` 则把每个连接转给宿主用户自己的 ssh-agent（Windows 上是 `\\.\pipe\openssh-ssh-agent`，其他系统是 `SSH_AUTH_SOCK`）。配置文件里只有私钥的路径。
  - 通道：网络栈内部的专用地址 `192.168.5.4:6010` 由监管进程在进程内直接应答，宿主上不监听任何端口，也不受宿主访问的限制。机器里由 systemd 的 `systemd-socket-proxyd` 把 `/run/cago/ssh-agent.sock`（属主 cago，权限 0600）转到这个地址，并设置 `SSH_AUTH_SOCK`，所有进程（不只是交互式会话）都能用。ssh-agent 里密钥的注释只是文件名，不透露宿主上的路径。

### 区域设置

系统语言和时区，默认都跟随宿主。选择中文、日文、韩文时，顺带选中 `cjk-fonts` 工具（快捷设置，见上）。

### 新建

- **两种用法**：`CreateMachine` 可以只给名称、显示名、模板和身份（命令行的用法），按模板生成配置；也可以给完整的 machine.yaml（`yaml`，界面的新建向导用模板预填好再让用户改），一步建好，不会留下一台只按模板建好、后面的配置没写进去的机器。`CreateIdentity` 同样可以只给名称（空身份），或给完整的 identity.yaml。
- **带 YAML 时**：名称以 YAML 为准，请求里的其他字段必须为空，否则报 `InvalidArgument`，原因代码 `yaml-exclusive`，字段路径是给了的那个字段（`name`、`displayName`、`template`、`identity`）；不从模板合并。校验和 `Apply*` 相同（格式、单份配置、与身份合并、工具目录），但没有"磁盘只能扩大"这类与旧配置比较的检查；不合法时什么都不建，错误带原因代码和字段路径。绑定的身份不存在时是 `not-found`，字段路径 `identity`，metadata 的 `identity` 是身份名（两种用法都是）。
- **只保证配置是原子的**：机密和代理密码不在新建里，创建成功后另外写入（`SetSecret`）；界面的向导不提供它们的输入，创建后在设置里填。
- **旧版 cagod** 不认识 `yaml`，proto3 会静默丢弃它，只按其他字段处理。界面在与 cagod 版本不一致时禁用新建和编辑（见 §10），命令行仍用旧用法，不受影响。

### 修改配置

- 可以修改：CPU、内存、挂载、`workdir`、出口、宿主访问、端口转发、身份、区域设置、工具、脚本、环境变量。**下次启动机器时生效。**
- 端口转发也不例外：Lima 的 hostagent 只在机器启动时读取端口转发规则，运行中不能更新，所以保存只写入配置，规则下次启动时生效。
- 不能修改：镜像和 CPU 架构；磁盘只能扩容，不能缩小。

### 快照、运行时长与磁盘占用

- **快照**只能在机器停止时创建、恢复、删除（运行中返回 `machine-state`）。从未启动过的机器还没有磁盘：`ListSnapshots` 返回空列表（这个判断在检查 Cago 的 QEMU 之前，没有 QEMU 也能列出），创建快照返回 `machine-state`（状态 `not-created`）。
- **备注**：创建快照时可以写一行备注（`CreateSnapshotRequest.note`；命令行 `cago snapshot create --note`，`cago snapshot ls` 多一列"备注"）。首尾空白去掉，空的视为没有；按控制字符的规则校验（`control-char`，字段 `note`，见 §6"错误的原因代码"）。备注是 Cago 自己的数据，不改 Lima 的快照格式：存在机器目录里的 `snapshot-notes.json`（按快照名称），不进 `machine.yaml`，所以写备注不改变配置的版本；删除机器时随目录删除，删除快照时删掉对应的一条，用同一个名称再建快照时覆盖旧的；读取时只给出还存在的快照的备注，读不出备注时快照照常列出。同一台机器的快照操作在应用层串行执行，备注跟得上。快照已建好、备注没写成时返回 `snapshot-note`（带 `machine`、`snapshot`），快照事件照常发出。`CreateSnapshot` 的响应回带建好的快照（名称规范化后的、保存下来的备注）：旧的 cagod 不认识备注字段、响应里没有快照，客户端据此判断备注没被保存（命令行告警；界面报 `note-not-saved`）。
- **单个快照没有"大小"**：Lima 的快照是 qcow2 的内部快照，和当前磁盘共享数据，单个快照占多少空间没有明确定义，所以不显示；显示的是机器的总磁盘占用，注明"含快照"。
- **磁盘占用**：`ListMachines` 的 `disk_used`（字节）是机器在存储目录里的实例目录在宿主磁盘上实际占用的空间（文件系统分配的大小，不是稀疏磁盘文件的表观大小），包括快照、后备盘和日志；跟随指向文件的符号链接（迁移过来的实例 `disk` 指向 `diffdisk`，后备盘可能在别处），同一个文件只算一次。Linux、macOS 用 `Stat_t.Blocks*512`；Windows 用 `GetFileInformationByHandleEx(FileStandardInfo)` 的 `AllocationSize`，打开时只申请 `FILE_READ_ATTRIBUTES` 并共享读写删除，不影响运行中的 QEMU。机器没运行时也能给出；用量可以超过配置的磁盘大小。读取时持有存储目录的读锁（不等机器的启动或停止），搬迁期间等搬完；文件在读取中消失按 0 计。读不出时这个字段不设，列表照常返回。
- **运行时长**：`ListMachines` 的 `started_unix` 是本次启动的时间，取 `ha.pid` 的修改时间（hostagent 起来后写入，跨平台，cagod 重启后仍然正确），只对运行中的机器给出（正在启动、停止的没有）。
- 两个字段都是 `optional`：未设置表示"不知道"（读不出，或旧的 cagod），客户端显示"未知"，不显示 0。

## 8. 网络

- **出口**有直连、代理、离线三种。代理模式在宿主侧的用户态网络里强制执行，代理不可用就断网，DNS 也经代理解析（ADR-0003）。第一版支持 HTTP、HTTPS、SOCKS5（含认证，认证信息作为机密保存），协议实现可插拔，以后会扩展。代理地址可以填宿主的 `127.0.0.1`。
- **宿主访问**默认关闭，按端口开放；代理模式下，访问宿主的流量不经过代理。
- **端口转发**默认自动转发到宿主 `127.0.0.1` 的同号端口；端口被占用时换一个空闲端口并告诉用户。也支持手动配置固定规则，包括对局域网开放。
- 每台机器有独立的网络栈，机器之间网络互相隔离。

### 网络栈（ADR-0003，`internal/egress`）

QEMU 不再使用自带的 slirp。Lima 启动 QEMU 之前，监管进程在实例目录的 `net.sock` 上提供 Cago 的用户态网络栈，并通过环境变量 `CAGO_NETSTACK_SOCKET` 让 QEMU 驱动以 `-netdev stream` 接入。地址和 slirp 相同（网段 `192.168.5.0/24`，网关即宿主 `.2`，DNS `.2`/`.3`，机器 `.15`），Lima 的开机脚本不用改。机器发起的每个 TCP 连接都由同一个拨号器建立，出口就在这里强制执行；SSH 端口也由这个网络栈从宿主转进来。

各部件的来源：

| 部件 | 来源 |
|---|---|
| 协议栈（IP、ARP、TCP、UDP、ICMP） | gVisor netstack |
| 交换机（QEMU 的连接）、DHCP、DNS | gvisor-tap-vsock 的公开包 |
| TCP 转发、UDP 转发器、ping 转发器 | Cago（`internal/egress`） |

- **写给 QEMU 是同步的**：交换机在写帧的一方的协程里直接写 QEMU 的连接，QEMU 不读时写帧的一方就等着。TCP 因此有背压（不丢帧，QEMU 恢复读后照常传完）。UDP 和 ping 转发器各有一个发往机器的有界队列（256 项）和自己的写协程：会话的读写循环和等回复的 ping 只往队列里放，从不等机器；队列满了就丢这一个数据报或回复并计数。写协程随交换机一起等待，QEMU 停读时整体停下。
- **UDP 转发器**（只在直连模式）：用 gVisor 的 `udp.Forwarder` 拿到每一路会话（机器的地址和端口 → 目标的地址和端口），每路会话一个宿主 UDP 套接字，两个方向各一个循环。目标是网关时连宿主的 `127.0.0.1`，只放行宿主访问给的端口；链路本地地址（`169.254.0.0/16`）和广播地址丢弃。发往机器的数据报经上面的队列写回，写不进就丢包并计数。两个方向都 60 秒没有数据报就关闭会话；每台机器最多 1024 路会话，再多时关闭空闲最久的一路。宿主套接字收到 ICMP 差错时关闭会话并记下，机器在这一路的下一个数据报由转发器回同样的 ICMP 差错（引用这个数据报的 IP 头和前 8 字节，RFC 792），于是端口不可达时机器里的程序看到"连接被拒绝"。宿主能拿到多少因平台而异：Linux 给套接字开 `IP_RECVERR`，从错误队列读出差错的类型、代码和报告它的路由器，全都原样送回；macOS 只报端口不可达和主机不可达（网络不可达也报成主机不可达），不报 TTL 超时，也不给路由器地址；Windows 只报端口不可达（Go 默认关掉了这个报告，转发器用 `SIO_UDP_CONNRESET` 重新打开），不给路由器地址。拿不到路由器地址时，差错的源地址用机器发往的目标地址。
- **ping 转发器**（只在直连模式）：只转发 echo 请求。宿主用不需要特权的方式发出（Windows 用 iphlpapi 的 `IcmpSendEcho2`；Linux、macOS 用 ICMP 数据报套接字，Linux 要求 `net.ipv4.ping_group_range` 包含当前用户的某个组，见"宿主检查"），等回复最多 5 秒，回复按原请求的标识和序号构造后送回机器，超时就不回。网络对 ping 回的是 ICMP 差错（目标网络、主机、协议、端口不可达，TTL 超时，参数问题）时，转发器给机器回同样类型和代码的差错，源地址是报告差错的路由器（平台给不出、或这个地址落在机器自己的网段时用 ping 的目标地址），内含原 echo 请求的 IP 头和前 8 字节，所以机器里的 ping 显示和宿主一致；Windows 从 `IcmpSendEcho2` 的状态码（`IP_DEST_*`、`IP_TTL_EXPIRED_*` 等）和回复里的地址得到差错，Linux 从套接字的错误队列（`IP_RECVERR`），macOS 从数据报套接字收到的差错报文。这类差错是正常的网络应答，只记调试日志；发送失败、资源不足等本地错误才按下面的限频记警告。同时等回复的请求最多 64 个，再多就丢弃。网络栈自己的地址（网关 `.2`、DNS `.3`）由 gVisor 直接应答，不转发（转发会让机器收到两份回复）。
- 两个转发器出错时打日志（同一类每 10 秒最多一条，附带期间省略的条数），并计数；计数在测试里可以读到。
- **关闭顺序**（`Network.Close`）：先让两个转发器不再开始新的会话和 ping，再取消它们的上下文，关掉宿主侧的监听和 QEMU 的连接（结束正等着 QEMU 的写），然后等所有转发器协程（会话循环、写协程、回收协程、等回复的 ping）结束，最后关闭协议栈。Windows 的 `IcmpSendEcho2` 不能中途取消，正在等回复的 ping 最多让关闭多等一个超时（5 秒）。

### 出口的强制执行

cagod 每次启动机器前，在实例目录写入 `egress.json`（出口方式和不含密码的代理地址），监管进程据此构造拨号器。代理密码是来源为 `proxy` 的机密，监管进程直接从系统凭据存储读取（它继承 cagod 的环境，所以算得出同一个安装实例的命名空间），从不写进文件或环境变量，也不注入机器。用户用 `cago secret set --proxy <机器>` 设置它（只有这台机器的代理地址带用户名时才允许），删除机器时一并删除。保存机器配置（`ApplyMachineConfig`，包括 `cago edit` 和界面）时，如果新配置不再用这个密码，保存成功后就删除它：不再是代理模式（直连或离线），或者代理的主机（不分大小写）、端口、用户名变了；协议、写法（如末尾斜杠）不同但账号相同，以及原样再保存，都不删。删除失败不让保存失败：响应带上新版本和 `proxy_password_left`（一个 `Problem`：原因代码、metadata 和英文消息，和错误的 ErrorInfo 一样），命令行和界面像 `secrets-left` 那样说明原因，并提示在系统凭据存储里手动删除名称含 `proxy/<机器>/` 的条目。

机密是否已设置用 `GetSecretStatus` 查询：机器、身份或代理密码三种范围，一次返回配置里声明的全部机密（也可以指定名称，没声明的名称算"未设置"），只说有没有值，从不返回值。它不拿配置锁，所以设置机密之后以设置操作的结果为准。旧 cagod 没有这个 RPC（`UNIMPLEMENTED`），客户端要显示"未知"，不能当作"未设置"。

| | 直连 | 代理 | 离线 |
|---|---|---|---|
| TCP（宿主以外） | 直接连接 | 经代理（HTTP CONNECT、HTTPS、SOCKS5），代理不可用即失败 | 拒绝 |
| DNS | 由宿主解析 | A 记录返回 `198.18.0.0/15` 里的替身地址，连接时换回域名交给代理解析；AAAA 不应答；其余拒绝 | 全部拒绝 |
| UDP、ICMP | 转发 | 丢弃（代理承载不了） | 丢弃 |
| 网关（宿主） | 宿主访问：只放行配置的宿主端口（TCP、UDP），直连宿主的 `127.0.0.1`，不经代理；默认一个都不放行 | 同左 | 同左 |

## 9. 界面语言

命令行输出和界面都提供中文和英文，默认跟随系统语言，可以手动切换。代码标识符、API、日志的关键字段一律用英文，即术语表里括号中的写法。

- **命令行**每次运行时决定语言：`CAGO_LANG`，否则跟随宿主语言，不保存设置。命令行的帮助（`--help`）也随语言：命令和子命令的说明、选项的说明，以及 cobra 自带的文字（用法、可用命令、选项等标题，`help`、`completion` 命令和 `--help` 选项的说明），文案和输出一样放在 `internal/i18n`（`cli.<命令路径>`）；`NAME`、`[command]`、`[flags]` 这类语法占位符和选项的类型名保留英文。
- **界面**依次看 `CAGO_LANG`、`ui.yaml` 里用户的选择、系统语言。在界面里切换语言不影响命令行：终端和界面常常习惯用不同的语言。全局设置页里可以选"跟随系统、中文、English"，切换立即生效：Go 侧替换翻译用的语言（原子地替换，事件和错误文案随之改变），写入 `ui.yaml`，再发一次"需要重新加载"，前端作废缓存，已翻译的文字（例如失败原因）按新语言重新读取；前端的文案跟随 `AppService.Info` 的语言切换。设置了 `CAGO_LANG`（且是中文或英文）时，界面不能切换，并说明"语言由环境变量 CAGO_LANG 决定"。
- **`ui.yaml`**（界面偏好服务 `UIPrefsService` 和 `cmd/cago-ui` 读写，路径由 `cmd/cago-ui` 用 `platform.ConfigDir` 算出后传给 `internal/ui`）：语言的选择、窗口的大小和位置、是否最大化、终端面板的高度。读不了或值不可用时当作没有设置，不妨碍界面打开；整体写入临时文件再改名，不留半个文件。窗口关闭时保存正常大小和位置；最大化时关闭，保存它最后的正常大小和位置（`ui.WindowMemory` 在窗口移动、改变大小时记下）并记"最大化"，下次打开时恢复最大化，取消最大化时回到那个大小和位置；最小化、全屏时不保存，保留上一次的。下次打开时用这个大小，位置还在某块屏幕的工作区里（标题栏露出至少 100 像素宽）才恢复，否则在默认位置打开。Linux 的 Wayland 会话里程序读不到也设不了窗口位置（Wails 读位置时静默返回 0,0），所以只记大小；是否是 Wayland 由程序自己看 `GDK_BACKEND` 的第一项、`WAYLAND_DISPLAY` 和 `XDG_SESSION_TYPE` 判断（`ui.WindowPositionKnown`）。屏幕在程序运行后才知道，所以窗口先在默认位置按保存的大小打开，页面就绪后再移到保存的位置；要恢复最大化的，移过去之后再最大化（在原来那块屏幕上），没有位置可恢复时（例如 Wayland）一打开就是最大化。Wayland 上读得到也设得了最大化，由合成器决定放在哪块屏幕。终端面板的高度在拖动停下后保存。
- **工具和模板的说明**是数据，不是界面文案：API 同时给出英文和中文（见 §6 配置文件），由客户端按语言挑选。
- **原因代码的文案只有一份**：在 `internal/i18n` 里，命令行和界面的 Go 服务都经 `internal/i18n/reason` 把原因代码翻译成文案，界面的语言由 Go 侧决定后告诉前端。界面自己的文案放在前端。

## 10. 桌面界面（ADR-0005）

### 分层

```
前端（React）      ui/src/          只管显示和交互
   ↓ Wails 生成的绑定：方法调用、带类型的事件（ui/bindings/）
界面的 Go 服务     internal/ui      把 API 翻译成界面要的形状，转发，本地化
   ↓ gRPC（api/gen）
cagod              业务全在这里
```

业务只在 cagod，和命令行一样。`internal/ui` 是专为界面服务的薄层，前端只做显示。

### 界面的 Go 服务（`internal/ui`）

- **按资源划分服务，不按页面**：机器、快照、身份、模板、工具、宿主检查、全局设置、界面偏好（读写 `ui.yaml`）、终端；资源稳定，页面会变。`cmd/cago-ui` 只做组装：确保 cagod 在运行并连接（`client.Ensure` 加 `client/autostart`，和命令行共用，见 §2）、决定语言、注册服务、开窗口。
- **给前端的数据结构单独定义**，不直接返回 proto 类型：proto 的 oneof 和内部字段生成到 TS 里很难用，界面要的形状（例如列表的一行合并了状态、启动进度和失败原因）也和 API 不同，隔一层后 API 演进时前端不必跟着改。导出方法的签名里不能出现 `api/gen` 的类型，由测试检查。
- **只依赖** `client`、`api`、`i18n`、`config`（见 §2）和 `domain` 的纯类型，不碰 `app`、`store`、`runtime` 等适配层，也不启动进程（depguard 的 `ui-layer` 规则）。
- **不 import Wails**：服务是普通的 Go 结构体，由 `cmd/cago-ui` 注册给 Wails；要发事件、弹系统对话框，也经 `internal/ui` 自己定义的小接口，由 `cmd/cago-ui` 注入 Wails 的实现（例如选文件夹和文件的 `FolderPicker`：全局设置服务用它让用户选择新的存放位置，身份服务用它选 SSH 私钥，标题由 Go 侧翻译，测试里换成假实现）。这样 `internal/ui` 在任何平台上编译和测试都不需要 GTK（Linux 上只有编译 `cmd/cago-ui` 才需要 GTK 4 和 WebKitGTK 6.0 的开发包）。
- **连接 cagod 在后台进行**：窗口立即打开，服务的方法等连接结束；前端先问语言和版本，再等 cagod 的状态，期间显示"正在连接"，失败时显示原因和日志位置。
- **不保存业务状态**，只有连接状态：
  - **事件**：只订阅一次 WatchEvents，翻译成带类型的界面事件（机器状态、启动进度、端口变化、同步状态、机器配置已保存、快照变化、身份变化、与 cagod 的连接；端口变化按机器的配置标出固定规则、对局域网开放和因宿主端口被占用而换了号，固定规则停止监听时仍列出，显示"未监听"），经 `internal/ui` 的 `Emitter` 接口发出，由 `cmd/cago-ui` 用 Wails 实现并逐个登记（`RegisterEvent`），生成的绑定因此带有每种事件的 TS 类型。失败的状态事件带上失败的操作（启动、停止）和启动失败在哪一步。订阅断开后带退避地重新订阅（gRPC 连接自己重连），期间状态栏显示"正在重新连接"。每次订阅建立（包括第一次：前端最初的读取可能早于订阅）和 cagod 报告丢弃了事件（`dropped`）后，发出"需要重新加载"，前端作废全部缓存后重新读取，所以最后总与 cagod 一致。
  - **终端**：每个终端会话是一条 Wails 的 Stream（`app.HandleStream`），前端拿到的是和 WebSocket 同样接口的对象：机器的输出作为二进制帧推给前端，键盘输入和窗口大小发回 Go，再经一次交互式的 `Exec` 转给机器。终端数据**不走事件**：事件经 webview 的 `evaluateJavaScript` 送达，大块、高频时会大量占用内存，从主线程发出时还会乱序；Stream 走资源服务器（Go → 前端是挂起的长轮询，前端 → Go 是 POST），二进制、有上限的缓冲和背压、保证顺序，页面重载或窗口关闭时自动结束。**也不开本地端口跑 WebSocket**：资源服务器经自定义 URL scheme 提供内容，无法升级成 WebSocket；另开一个本机端口，本机的其他进程和浏览器里的网页都能连上它，而它背后是"在机器里执行命令"，和 cagod 不开 localhost TCP 是同一个理由。同类桌面应用也都用进程内的通道传终端数据（Electron 的 IPC、Tauri 的 Channel）。Stream 是 Wails v3 新加的，万一不可用，退路是把输出切成不超过 8 KB 的小块经事件发送，仍不开端口。
- **错误**统一转成 `{原因代码, 已翻译的文案, 字段路径, 行号}`：字段路径按 machine.yaml 的写法（`resources.disk`、`mounts[1].host`），前端在 `lib/fieldPath` 一处转成表单的写法（`mounts.1.host`）；有字段路径的在对应表单项下提示，关于 YAML 文本的（字段路径或语法错误）带上行号，在 YAML 编辑器里标出；编辑设置时其余的显示在表单顶部，别处弹出提示。文案不带字段路径（显示在字段旁），命令行的文案则以字段路径开头（`reason.Describe` 与 `reason.Message`）。界面自己校验出的错误用 cagod 的原因代码（见 §6"错误的原因代码"）。机器状态事件里的失败（`Failure`）也带原因代码和字段路径，文案按原因代码生成。
- **机器详情**（`MachineDetail`）带上实际安装的工具（`InstalledTools`，每个有全部来源和主来源）；`GetMachineTools` 失败时把错误放进 `ToolsError`，详情的其余部分照常返回。
- **运行时长和磁盘占用**在列表的一行（`MachineRow`）里：`Started`（毫秒）、`DiskUsed` 和 `DiskSize`（字节）；cagod 没给的是空，前端显示"未知"。详情页标题下显示运行时长（cagod 没给时退回界面自己看到它启动的时间），概览的"磁盘"显示"已用多少（含快照），共多少"和用量条（kit 的 `Meter`，超过 100% 时用量条标成错误色）。列表在机器启动完成、停止和快照变化时重新读取；cagod 不保存启动进度和失败原因，重新读到的一行状态没变时保留事件带来的这两项。
- **快照的备注**：`SnapshotService.Create` 带备注，备注不合规时错误的字段是 `note`；快照建好、备注没保存时（`snapshot-note`，或旧 cagod 的 `note-not-saved`）对话框关闭并弹出提示，快照照常出现在列表里。
- **编辑配置**：机器的设置表单是 `MachineSettings`，字段按 machine.yaml 命名和嵌套，所以错误的字段路径也是表单的字段；`internal/ui` 用 `config` 在 YAML 和它之间转换（`YAMLToSettings`、`SettingsToYAML`）。`SettingsToYAML` 把表单的值写进用户的原文（`config.EditMachine`，规则和限制见 §6"配置文件"）：只改表单改了的键，注释、键的顺序、引号和没写的项都保留，默认值不写进去；表单的值没变时原文逐字节不变。全局设置的镜像站（`SetImageMirrors`）也这样写进 `settings.yaml`。保存（`SaveConfig`）前先确认文本里的名称没变，因为 API 按文本里的名称替换机器。身份同样有 `IdentitySettings`（说明、git、SSH、机密的名称）和同名的转换、保存方法；机密不随表单保存，添加、替换、删除立即生效，返回声明后的机密名称和新版本（`SecretChange`），值只能写入，读不回来。
  - 表单要即时给出的规则判断不在前端重写：`ToolPlan` 用 `domain.ResolveMachineTools`（和 cagod 同一份代码，跟随宿主的语言换成 `GetVersion` 报告的宿主语言）算出哪些工具只是随别的工具一起安装（依赖不写进配置，显示为"会随 X 一起安装"）、哪些只因语言带上（中文字体的提示，默认工具开着时不出现，因为默认工具里已有）；保存时仍以 cagod 的校验为准。默认工具在表单里是一组，只有一个总开关（`defaultTools`），组里的工具仍可以单独选版本或打开开机更新，这时写进 `tools`。
  - 语言和时区：`LocaleChoices` 给出常用的列表（也可以输入其他合法值）和 cagod 启动时检测到的宿主语言、时区（`GetVersion` 的 `host_language`、`host_timezone`），"跟随宿主"显示这两个值，检测不到时显示"镜像默认"。
  - 代理密码不进 `MachineSettings`：先保存配置，再经 `SetProxyPassword`（`SetSecret` 的代理范围）写入凭据存储；写入失败时表单顶部提示，可以重试。
  - 机密是否已设置：机器服务和身份服务的 `SecretStatus`（`known` 为假表示 cagod 太旧、无法告知），身份的机密表格、机器设置的"机密"小节（只读，值用 `cago secret set` 设置）和出口小节（已存的代理密码；代理换了账号时提示要重新输入）显示"已设置/未设置/未知"。查询结果在收到机器配置或身份的事件时重查；设置机密或代理密码成功后直接按结果更新，不马上再查。
  - `SaveConfig` 返回 `SavedConfig`（新版本，以及旧代理密码没能删除时的 `proxyPasswordLeft` 说明）；编辑框架收到这样的警告时，在表单顶部显示，用户点"完成"后结束编辑。同时输入了新的代理密码时，新密码写在同一个条目上，不再显示这条警告。
  - 挂载的宿主目录可以手动输入，也可以用 `ChooseMountFolder`（同一个 `FolderPicker`）选。
- **新建**：机器服务和身份服务的 `Create` 接收向导填好的完整 YAML，一步建好（见 §7"新建"），返回名称和版本（`Created`）；错误和 `SaveConfig` 一样带字段路径和行号，身份不存在时文案里是身份的名称。
- **新建机器的向导**：三步，选模板或空白 → 名称和显示名 → 常用设置（身份，以及编辑表单的资源、工具、挂载小节），最后用模板服务 `NewMachine`（模板为空即空白机器，默认配置）给的 YAML 写入表单的值，交给 `Create`。名称的即时校验是机器服务的 `CheckName`（`NameCheck`）：按 `domain.ParseMachineName` 的规则，再查是否已有同名机器（`taken` 由前端给出）；大写不算错，提示会转成小写；不合法时给出原因和修正建议，建议由 `ParseMachineName` 反复检查、每次修正它报的第一个问题直到合法（非法字符换成"-"，数字开头加"m-"，去掉首尾的"-"，截到 32 个字符，保留字加"-1"，重名加"-2"起的后缀）。最终以 cagod 为准。打开向导的入口：列表栏的"新建机器"、没有机器时详情位置的欢迎页（可直接选模板）、快捷键注册表里的 Ctrl+N（跳到 `?newMachine=`），以及地址 `#/machines?newMachine=<模板名>`（空值为空白机器；模板页的"从这个模板新建机器"用它），打开后参数即清掉。
- **删除机器**：机器服务的 `Delete`；cagod 先停止运行中的机器，删除磁盘、快照和配置，最后删除机密和代理密码。最后一步失败时机器已不存在，`Delete` 查到这一点后返回 `secrets-left`，文案说明如何在系统凭据存储里手动删除（条目名含 `machine/<名称>/` 或 `proxy/<名称>/`），前端照常把它当作已删除，并在列表上方保留这条提示。删除放在详情最后一节，确认对话框说明会删除什么、挂载的宿主目录不受影响。
- **模板**：模板服务（`TemplateService`）的 `Config` 给模板页模板的完整配置（`TemplateConfig`）：文件原样的 YAML、两种语言的说明、模板写了的字段（`SetFields`，按 machine.yaml 的路径，如 `resources.cpus`、`egress.mode`、`tools`）和由它建出的机器的配置（`TemplateMachine`，形状同机器详情，没写的是默认值）。`NewMachine` 给新建向导预填用的机器配置（`NewMachineConfig`）：完整的 machine.yaml（`kind: Machine`，带名称，配置与 `Template.Instantiate` 相同，可以直接交给 `Create`；文本是模板文件的原文，去掉说明，模板没写的项不写，空白机器只有文件头和名称）和其中表单的部分；模板建议的身份在本机不存在时去掉它，`DroppedIdentity` 写明去掉的名称，由向导提示。
- **生成的绑定不与全局同名**：绑定里的类型按 Go 类型命名，前端导入后会遮住同名的全局（例如错误类型叫 `ServiceError` 而不是 `Error`）；`internal/ui` 的测试检查绑定里没有 `Error`、`Map`、`Set` 这类名字。
- **版本不一致时只读**：连上的 cagod 和界面版本不一致（`CagodStatus.Mismatch`）时，界面可能发送这个 cagod 不认识、会被静默丢弃的字段，所以前端（`useWritesBlocked`）禁用会写配置的操作：新建、删除机器、编辑机器的设置、保存镜像站、移动存储位置；顶部的提示说明原因。启动、停止、快照等操作不受影响。
- **别处的修改**：编辑从读到的版本开始，保存时带上它（见 §6"配置的版本"），返回新版本。前端把每台机器"已知的最新版本"放在缓存里（读取、保存、`machine:config` 事件都会更新它）；编辑中发现它和自己读到的不同、且不是自己刚保存得到的，或者保存被拒绝（`config-changed`），就提示配置已在别处被修改，保存按钮禁用，提供"复制我的 YAML"（不丢掉已输入的内容）和"重新加载"（重新读取并从头编辑）。全局设置的镜像站没有事件，只在保存被拒绝时提示；重新加载后输入框里的内容保留，可以再保存。前端收到配置事件时重新读取这台机器的详情和列表，快照事件重新读取快照列表，身份事件重新读取身份列表和绑定这个身份的机器的详情。

### `ui/bindings` 与 `api/gen`

| | `api/gen` | `ui/bindings` |
|---|---|---|
| 生成自 | proto | `internal/ui` 的服务方法和数据结构（`wails3 generate bindings`） |
| 语言 | Go | TypeScript |
| 连接 | 命令行、界面 ↔ cagod，跨进程 | 界面的前端 ↔ 界面的 Go 部分，同一个程序 |
| 性质 | 对外契约，带版本号，遵守演进规则 | 内部契约，两半总是一起编译发布，可以随意改 |

前端看不到 proto 类型，`internal/ui` 夹在中间做转换。两者都是生成的代码，都提交进仓库，改动在审查时看得见；CI 重新生成后与提交的不一致即失败。

### 前端的目录

```
ui/
├─ bindings/              Wails 生成，不手改
└─ src/
   ├─ app/                外壳：骨架（导航栏 | 列表栏 | 详情栏，底部终端面板、状态栏）、路由表、
   │                      导航注册表（图标、文案键、路由、快捷键）、快捷键注册表
   ├─ kit/                Cago 的组件库
   │  ├─ tokens.css       全部设计变量：颜色、字体、间距、圆角、阴影、动效
   │  ├─ base.css         全局基础样式
   │  ├─ icons.ts         统一导出图标，固定描边和尺寸
   │  ├─ <组件>/          每个组件一个目录：.tsx + .module.css
   │  └─ catalog/         组件目录页：每个组件的全部状态排在一页，开发模式下打开
   ├─ lib/
   │  ├─ api/             唯一能 import bindings 的地方：统一错误和缓存；附带一个内存里的假实现
   │  ├─ events.ts        接收 Go 的事件，更新缓存
   │  ├─ i18n/            界面自己的文案（zh.json、en.json）
   │  └─ format.ts        字节、时长、相对时间
   └─ features/           一个功能一个目录，对外只暴露 index.ts
      ├─ config-editor/   编辑框架：表单和 YAML 两个标签、按版本保存、别处的修改，由机器和身份的编辑器填入各自的小节
      ├─ machines/        列表、详情（sections/ 下每节一个组件加注册表）、编辑的小节、新建向导
      ├─ identities/      列表、详情、新建、编辑的小节、删除、机密
      ├─ terminal/  templates/  tools/  host-check/  settings/
```

- 地址在 hash 里（`#/machines/work`）：Wails 的资源服务器不会把未知路径回退到 `index.html`。
- Vite 把前端构建到 `ui/dist/app`，`ui/assets.go` 嵌入它；提交的 `ui/dist/.gitkeep` 让没构建前端时 Go 代码也能编译。
- 绑定由 `go generate ./cmd/cago-ui` 生成（`wails3` 的版本由 `hack/tools/wails/go.mod` 固定，要和主 `go.mod` 里的 Wails、`ui/package.json` 里的 `@wailsio/runtime` 一起升级）。

### 依赖与样式规则

由 ESLint（eslint-plugin-boundaries）和 Stylelint 检查：

| 目录 | 可以 import | 不可以 |
|---|---|---|
| `kit/` | 第三方的界面库 | `features`、`lib/api`、`bindings`、`app` |
| `features/x/` | `kit`、`lib`、其他功能的 `index.ts` | 其他功能的内部文件、`bindings`、第三方的界面库 |
| `lib/api/` | `bindings` | `features`、`app` |
| `app/` | 以上全部 | |

- **长什么样只在 `kit` 里决定**：Base UI、Lucide、CodeMirror、xterm.js 只有 `kit` 能 import，功能用的都是包装好的组件，换底层库只改 `kit`。组件库不认识业务，例如状态标记只接受"运行中、忙碌、出错、停止"这类通用状态，由功能代码映射。
- **功能的 CSS 只写布局**（grid、flex、间距、尺寸，且用变量），颜色、边框、圆角、阴影、字体一律不写；需要新外观就在 `kit` 里加变体。
- **字面量的值只出现在 `tokens.css`**：以后的主题就是另一套变量的取值，界面上现在不提主题。
- **`bindings` 只有一个入口**（`lib/api`）：错误处理和缓存规则只写一次，测试只换这一处。

### 选型

| 用途 | 选择 |
|---|---|
| 框架和构建 | React 19、TypeScript（严格）、Vite、pnpm |
| 底层组件 | Base UI（无样式；比 Radix 维护活跃，shadcn/ui 自 2026 年 7 月起也默认用它），样式自己写，不用 shadcn/ui 和 Tailwind |
| 样式 | CSS Modules + `tokens.css` 的变量 |
| 图标 | Lucide，1.5px 描边 |
| 数据 | TanStack Query（cagod 状态的缓存，事件直接改缓存）；界面自身的状态用 Zustand |
| 路由 | TanStack Router：每个界面都有地址，参数带类型，可以从 Ctrl+K、宿主检查的提示直接跳到某个小节 |
| 表单 | React Hook Form；校验以 cagod 为准，前端只做名称格式这类即时提示 |
| 终端 | xterm.js |
| YAML 编辑器 | CodeMirror 6（比 Monaco 小一个数量级），以后接 JSON Schema 做补全 |
| 多语言 | i18next；原因代码的文案由 Go 侧给出（§9） |
| 测试 | Vitest + Testing Library，跑在 `lib/api` 的假实现上 |
| 代码检查 | ESLint（typescript-eslint、eslint-plugin-boundaries）、Stylelint、Prettier |
| 字体 | 界面用系统字体；随应用打包一套等宽字体（JetBrains Mono，OFL），终端和 YAML 在各平台一致 |

### 界面布局

三栏：最左是窄导航栏（机器、身份、模板、工具、宿主检查、全局设置）；中间是列表栏（搜索、按状态筛选、键盘上下选择，每行直接有启动、停止、终端）；右侧是详情栏，一整页分节的文档，顶部的小节索引吸附在上方。终端在底部的停靠面板里，可以同时开多台机器的终端。底部状态栏显示后台服务的状态、宿主检查和快捷键。身份、模板、工具用同样的"列表 + 详情"结构。全局设置没有列表，是单独一页：镜像站（每行一个地址，整体保存，地址无效时在输入框下说明）和存放位置（显示当前位置；有机器在运行时不能搬迁，并列出要停止的机器；选好文件夹后开始搬迁，期间显示正在搬到哪里）。

机器的设置页有两种编辑方式，编辑的是同一份配置：**表单**覆盖常用项（显示名、身份、资源、出口、挂载、端口转发、工具、区域设置、自动启动、空闲停止），**YAML 编辑器**可以编辑全部内容。表单没覆盖的字段始终能在 YAML 里改；新建机器用向导，只用表单。保存后提示"下次启动时生效"，端口转发也一样（见 §7"修改配置"）。

### 扩展

新东西只加在一个目录里，外加一行注册：

- **新页面**（例如镜像）：API 缺能力就先加 RPC（同命令行）；在 `internal/ui` 加服务和数据结构，在 `cmd/cago-ui` 注册并重新生成绑定；新建 `features/<名称>/`，用 `kit` 的列表栏和详情栏拼出页面；在导航注册表和路由表各加一项（导航和 Ctrl+K 都从注册表生成）；补中英文文案和假数据。
- **机器详情的新一节**：在 `features/machines/sections/` 加组件（拿到列表行和详情两份数据，都由事件保持最新），在同目录 `index.ts` 的注册表加一项（`id`、标题的文案键、组件、可选的"何时显示"），小节和小节索引自动出现；数据不够时在 `internal/ui` 的 `MachineDetail` 加字段。
- **新配置字段**：不做任何事，YAML 里就能改；要进表单，就在 `internal/ui` 的 `MachineSettings` 按 machine.yaml 的名称加字段，在 `features/machines/edit/` 的对应小节加控件（新小节是一个组件加 `registry.ts` 的一项：`id`、标题的文案键、它编辑的字段、组件；字段决定保存错误显示在哪一节）。身份的表单同理：`IdentitySettings` 加字段，`features/identities/edit/sections.tsx` 加控件。小节要立即保存的操作（例如机密）经编辑框架的 `applyOwnChange` 执行，编辑器接过它带回的版本，不会当成别处的修改。
- **新事件**：`internal/ui` 加一种界面事件（类型、名称常量、`EventName` 方法），在 `cmd/cago-ui/events.go` 登记一行（漏登记由 `internal/ui` 的测试发现）并重新生成绑定，`lib/events.ts` 加一个处理函数，写明它改缓存的哪一块（漏写由类型检查发现）。
- **新错误原因**：只在 `internal/i18n` 加文案，命令行和界面同时生效。
- **新快捷键**：在快捷键注册表里登记，快捷键说明自动出现。

### 测试（ADR-0012）

- `internal/ui` 连 `internal/cagodtest` 的进程内 cagod（真的服务层和应用层，假运行时）测试转换规则和错误映射，同命令行。
- 前端的组件和页面跑在 `lib/api` 的假实现上（内存里的机器等数据，能模拟启动进度和失败）。`pnpm dev:fake` 不需要 cagod，在浏览器里打开整个界面和组件目录页。
- 带真 cagod 和 Wails 窗口的端到端测试，等界面稳定后再定。

## 11. 待验证与待定事项

| 事项 | 状态 | 说明 |
|---|---|---|
| Windows 的目录挂载 | 已实现（ADR-0013） | 共享用 reverse-sshfs，需要性能和变化通知的目录设为同步，见第 5 节。 |
| Windows 的控制通道 | 已实现（[#1](https://github.com/kakala666/Cago/issues/1)） | 见第 4 节"guest agent 通道"。 |
| genericcloud 内核的驱动 | 部分已验证 | 内核 6.12 cloud 版：没有 9p，virtiofs 和 FUSE 内建（所以 Linux 宿主改用 virtiofs）。vsock 和以后的图形需求仍待确认，必要时在镜像里换成通用内核。 |
| 镜像预装的软件 | 已完成 | 两种镜像都预装 `rsync`、`sshfs`（否则 Lima 第一次开机现场 `apt-get` 安装，离线或代理不通时装不上，CI 上曾因此开机 8 分钟），并调高 `fs.inotify.max_user_watches`。 |
| 遥测 | 待定 | 目前不做。以后如果加入，只能用第一次启动时随机生成的 UUID 区分安装，不得使用任何能识别用户的信息（git 凭证、用户名、机器信息等）。 |

## 12. 路线图

| 里程碑 | 内容 |
|---|---|
| **M1** 命令行预览版（Windows 和 Linux） | 解决 Windows 的挂载和控制通道；`cagod` 加命令行；机器、身份、模板、工具；出口；Debian 13 镜像，可配置镜像站下载；Linux 使用宿主的 QEMU/KVM 和 virtiofs；宿主检查（`cago doctor`）、自动启动 cagod、长操作的进度；预览版发布包（Windows x64 自带打过补丁的 QEMU，Linux x64，Linux arm64 能构建但未完整验证）；macOS 的接缝理清并测好（ADR-0016） |
| **M2** | 桌面界面（Wails v3，ADR-0005） |
| **M3** | 第一个安装包（Windows 和 Linux），随登录启动 cagod |
| macOS | Virtualization.framework（vz），等有了托管的 Apple Silicon Mac 再做（ADR-0016） |
| 之后 | 图形应用的单窗口转发、更多代理协议、可选的 Hyper-V 后端、把装好的机器存为本地镜像 |
