# 挂载可以选择同步，由内嵌的 Mutagen 实现

QEMU 的 Windows 版没有 9p 和 virtiofs，Windows 宿主上的目录只能经网络协议（reverse-sshfs）共享给机器。这种方式在大量小文件时很慢（`node_modules`、`.git`），机器里也收不到宿主那边修改文件的变化通知（热重载、监听编译都依赖它）。

因此每个挂载都可以选择**同步**（`sync: true`）：机器里另存一份副本，放在 ext4 上，由 Mutagen 的同步引擎与宿主目录双向同步。这是挂载的一个通用属性，与平台无关，Linux 和 macOS 宿主上也可以用。不设置时，挂载以**共享**方式接入：Windows 上用 reverse-sshfs，Linux 和 macOS 上用 virtiofs。

默认用共享而不是同步，是因为同步要在机器里另存一份完整副本：大目录（例如整个家目录）不适合，而只有用户自己知道哪些目录值得同步。这和 Docker Desktop 的 Synchronized file shares（同样基于 Mutagen）是同一种做法。

## 考虑过的方案

- **只用 reverse-sshfs**（Lima 和 Multipass 在 Windows 上的默认做法）：兼容性最好，但小文件多时很慢，也收不到变化通知。
- **SMB/CIFS**（Vagrant、Multipass 的原生挂载）：比 SSHFS 快，但创建共享要管理员权限，要处理凭据和防火墙，元数据操作仍然慢，同样收不到变化通知。
- **NFS**：Windows 客户端版没有 NFS 服务端，Vagrant 也明确不支持 Windows 宿主。
- **rsync 单向同步**：机器里的修改回不到宿主。
- **在 Windows 版 QEMU 上实现 virtiofs**：需要 vhost-user 等 Windows 上没有的机制，工作量和维护成本太高。
- **只同步一个特殊的"工作区"**（Cago 早先的做法）：为一个目录单独造了一个概念，用户也无法同步别的目录。已改为挂载的通用属性（ADR-0015）。

## 后果

- 同步的挂载在宿主和机器里各有一份，占用两份磁盘；第一次同步需要时间；单个同步大约以 200 万个文件为上限。
- 两边同时修改同一个文件会产生冲突。采用 Mutagen 的双向安全模式：冲突时不覆盖任何一方，由用户处理。只读的挂载用单向镜像，机器里的修改会被还原。
- 宿主目录是权威：开始同步时先清空机器里的副本。恢复快照后也重新开始同步，回滚后的旧副本不会反过来覆盖宿主文件。代价是同步设置改变时，机器里还没同步回宿主的修改会丢失。所以家目录及其上级目录、与别的挂载互相嵌套的目录不能设为同步。
- 依赖和构建目录（`node_modules`、`.venv`、`target` 等）默认不同步，两边各自保留一份：原生模块分平台，跨平台共用反而出错，同时省下大部分文件数。
- Mutagen 的核心代码是 MIT 许可，Cago 只用 MIT 部分，不包含 `sspl` 目录下的代码。Mutagen 作为 Go 库嵌入 `cago-supervisor`，经 Cago 自己到机器的 SSH 连接启动它在机器里的代理，不依赖也不修改用户的 SSH 配置。
- Linux 版 Mutagen 只会定期全量扫描（递归监听在 SSPL 部分），文件多时空闲也持续占用 CPU。Cago 因此以 subtree 维护一份 Mutagen 副本（`third_party/mutagen`，删掉了 SSPL 代码），为 Linux 加上自己的 inotify 递归监听。20 万个文件时，空闲 CPU 从 1.2 个核降到 1%，单个改动 2–3 秒到达另一边。剩下的延迟来自每轮同步都要传送、比对完整的文件清单。
