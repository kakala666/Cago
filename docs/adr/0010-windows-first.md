# 第一版只支持 Windows，架构保持跨平台

> 已被 [ADR-0016](./0016-windows-and-linux-preview.md) 取代：命令行预览版支持 Windows 和 Linux，macOS 等有了托管的 Apple Silicon Mac 再做。

第一版只交付 Windows 版本，macOS（Virtualization.framework）和 Linux（QEMU/KVM）放到第二阶段。但从第一天起，代码就按跨平台的分层来组织：平台差异集中在 `internal/platform` 和运行时适配层。

先做 Windows，是因为主力用户在 Windows 上，而且 Windows 的技术风险最高（目录挂载性能、没有 vsock），应该最先验证。macOS 还需要 Apple 开发者账号签名，可以推后。
