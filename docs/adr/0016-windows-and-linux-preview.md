# 命令行预览版支持 Windows 和 Linux，macOS 等有了托管的 Apple Silicon Mac 再做

取代 ADR-0010。

命令行预览版正式支持 Windows 和 Linux 两个平台。macOS 这次不实现，但它需要的接缝（后端选择、监管进程的驱动接入点）现在就理清并测好，macOS 的代码一直能编译、单元测试一直在 CI 里跑，等有了托管的 Apple Silicon Mac 再接入 vz。

ADR-0010 把 Linux 和 macOS 一起推到第二阶段。实际上 Linux 已经能跑：Lima 原生支持 QEMU/KVM，virtiofs 比 Windows 上的 reverse-sshfs 更好，缺的只是宿主检查和文档。macOS 则卡在验证条件上：GitHub 托管的 Apple Silicon runner（包括 larger runner）和 WarpBuild 的 macOS runner 都不支持嵌套虚拟化，跑不了虚拟机；Intel runner（如 `macos-15-large`，Lima 自己就在上面跑 vz 的集成测试）能跑 vz，但只能覆盖 x86_64。没有能在 CI 里验证 Apple Silicon 的环境，就不能把 macOS 当作支持的平台发布。

已经确定的两条：

- **Linux 使用宿主自己装的 QEMU**，不随 Cago 自带。这样不用多下载一份，也能跟着发行版的安全更新走。由宿主检查确认 `qemu-system-<arch>` 的版本和当前用户对 `/dev/kvm` 的访问权限，不满足时给出具体的安装或修复命令。Windows 仍然自带打过补丁的 QEMU（ADR-0002）。
- **Linux 上没有 Secret Service 时直接报错**，并告诉用户如何启用，不把机密退回到明文文件里。这符合安全默认值的立场（ADR-0007）：退回明文不是用户明确做出的选择，而是悄悄降低了安全性；用户确实想要别的存储方式时，应当是一个明确的选择，而不是出错时的兜底。

## 考虑过的方案

- **维持 ADR-0010，只发布 Windows**：Linux 用户不知道 Cago 能用，Linux 上的回归也要等到很晚才会发现。
- **三个平台一起发布**：macOS 在 CI 里无法验证 Apple Silicon，出口控制这条安全底线可能在 Mac 上悄悄失效而没人发现。
- **Linux 上也自带 QEMU**：要为每个发行版和架构维护一份构建，还要自己跟进安全更新。Linux 上的 QEMU 没有 Windows 那样必须打补丁的问题，最低版本由宿主检查把关就够了。

## 后果

- 路线图改为：M1 是 Windows 和 Linux 的命令行预览版；M2 是桌面界面；M3 是第一个安装包（Windows 和 Linux）；之后再做 macOS。
- 预览版发布包覆盖 Windows x64、Linux x64、Linux arm64。Linux arm64 能构建，但还没有完整验证；Windows arm64 没有自带的 QEMU，暂不支持。
- CI 的单元测试包括 macOS（只编译和跑单元测试，不需要虚拟化），Linux 另有集成测试任务。
- 以后适配 macOS 的建议做法：日常用 Intel runner 跑 vz 的代码路径，发布前在托管的 Apple Silicon Mac mini 上验证。托管的机器如果作为自托管 runner，不能接受来自 fork 的 PR 触发。
- 架构仍然保持跨平台：平台差异集中在 `internal/platform` 和运行时适配层（这一点沿用 ADR-0010）。
