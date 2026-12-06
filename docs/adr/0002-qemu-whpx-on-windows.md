# Windows 上使用 QEMU + WHPX，而不是 Hyper-V 或 WSL2

各平台的虚拟化后端是：Windows 用 QEMU 加 Windows 虚拟机监控程序平台（WHPX）加速，macOS 用 Virtualization.framework，Linux 用 QEMU/KVM。

Windows 上不选 Hyper-V，是因为它要求专业版及以上，会把家庭版用户挡在门外。不选 WSL2，是因为所有 WSL2 发行版共用同一个虚拟机和内核，默认还共用网络栈，做不到机器之间真正的隔离，也没法对单台机器强制网络出口。

## 考虑过的方案

- **Hyper-V**：性能和系统集成最好，但只有专业版能用。以后可以作为可选后端，供专业版用户追求性能时切换。
- **WSL2**：最省事，但隔离和网络都不满足需求。

## 后果

- QEMU 的 Windows 版没有 9p 和 virtiofs，Windows 上的目录挂载性能是主要的技术风险，需要单独设计方案（见 ADR-0013）。
- QEMU 的 Windows 版没有 vsock，宿主和机器之间的控制通道要换别的传输方式。
