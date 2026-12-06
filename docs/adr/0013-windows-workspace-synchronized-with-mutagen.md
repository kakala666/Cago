# Windows 上的 Workspace 用 Mutagen 双向同步，其他 Mount 仍用 SSHFS

QEMU 的 Windows 版没有 9p 和 virtiofs，Windows 主机上的目录只能经网络协议进入 Machine。Workspace 是 Agent 和开发工具真正工作的地方：文件多（`node_modules`、`.git`），元数据操作频繁，还依赖文件变化通知（热重载、监听编译）。因此在 Windows 主机上，Workspace 由 Mutagen 的同步引擎在宿主目录与 Machine 内的 ext4 目录之间双向同步；其他 Mount（例如 Agent 的配置目录）文件少、要求实时一致，继续用 reverse-sshfs。用户看到的仍然只是 Mount 和 Workspace，同步是 Windows 上的实现方式，可以在配置中关闭（退回 SSHFS）。这与 Docker Desktop 的 Synchronized file shares（同样基于 Mutagen）是同一种做法。

## Considered Options（考虑过的方案）

- **全部用 reverse-sshfs**（Lima 与 Multipass 在 Windows 上的默认做法）：兼容性最好，但大量小文件时很慢，且 Machine 内收不到宿主侧修改的文件变化通知。
- **SMB/CIFS**（Vagrant、Multipass 的 native 挂载）：比 SSHFS 快，但创建共享需要管理员权限、要处理凭据与防火墙，元数据操作仍慢，同样收不到文件变化通知。
- **NFS**：Windows 客户端版没有 NFS 服务端，Vagrant 也明确不支持 Windows 主机。
- **rsync 单向同步**：Machine 内的修改回不到宿主。
- **在 Windows 版 QEMU 上实现 virtiofs**：需要 vhost-user 等 Windows 上没有的机制，工作量与维护成本过高。

## Consequences（后果）

- Workspace 在宿主和 Machine 内各有一份，占用两份磁盘；首次同步需要时间；单个同步约 200 万个文件的上限。
- 双方同时修改同一文件会产生冲突。采用 Mutagen 的双向安全模式：冲突时不覆盖任何一方，由用户处理。
- Mutagen 的核心代码是 MIT 许可；Cago 只使用 MIT 部分，不包含 `sspl` 目录下的代码。
- Mutagen 作为 Go 库嵌入 `cago-supervisor`，通过 Cago 自己到 Machine 的 SSH 通道连接其代理，不依赖也不修改用户的 SSH 配置。
- macOS、Linux 主机有 virtiofs/9p，不受此决定影响。
- Linux 版 Mutagen 只会定期全量扫描（递归监听在 SSPL 部分），文件多时空闲也持续占用 CPU，延迟取决于扫描间隔。Cago 因此以 subtree 维护一份 Mutagen 副本（`third_party/mutagen`，删除了 SSPL 代码），为 Linux 加上自己的 inotify 递归监听。20 万个文件时，空闲 CPU 从 1.2 个核降到 1%，单个改动 2–3 秒到达另一侧；剩余延迟来自 Mutagen 每轮同步都要传送、比对完整的文件清单。
- 宿主目录是权威：新建同步时先清空 Machine 内的副本。恢复快照后也重建同步，旧副本不会反过来覆盖宿主文件；代价是同步设置变化时，Machine 内尚未同步回宿主的修改会丢失。
- 依赖和构建目录（`node_modules`、`.venv`、`target` 等）默认不同步，两边各自保留一份：原生模块分平台，跨平台共用反而出错，同时省下大部分文件数。
