# Windows 上使用 QEMU + WHPX，而非 Hyper-V 或 WSL2

各平台的虚拟化后端为：Windows 使用 QEMU + Windows Hypervisor Platform（WHPX）加速，macOS 使用 Virtualization.framework，Linux 使用 QEMU/KVM。Windows 上不选 Hyper-V，是因为它要求专业版及以上，会把家庭版用户挡在门外；不选 WSL2，是因为所有 WSL2 发行版共用同一个虚拟机与内核、默认共用网络栈，无法做到 Machine 之间的真正隔离，也无法对单个 Machine 强制网络出口。

## Considered Options（考虑过的方案）

- **Hyper-V**：性能与集成度最好，但锁定专业版。日后可作为可选后端，供专业版用户追求性能时切换。
- **WSL2**：最省事，但隔离与网络都不满足需求。

## Consequences（后果）

- QEMU 的 Windows 版没有 9p 与 virtiofs，Windows 上的目录挂载性能是已知的主要技术风险，需要单独设计方案。
- QEMU 的 Windows 版没有 vsock，宿主与 Machine 之间的控制通道需要使用其他传输方式。
