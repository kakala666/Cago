# 默认镜像为 Debian 13 黄金镜像，Agent 在创建 Machine 时安装

Cago 默认使用自行构建的 Debian 13 黄金镜像：以 Debian 官方 genericcloud 镜像为基础，预装常用工具与运行时（如 Node.js 官方 LTS），提供 amd64 与 arm64 两种架构，首次使用时从多个下载源获取并校验 sha512。选择 Debian 而非 Ubuntu，是因为它更轻（没有 snap，预装服务少），同时保有 glibc 的生态兼容性（Alpine 使用 musl，很多 Agent 与预编译程序无法运行）。Agent 本身更新频繁，因此不打进镜像，而是在创建 Machine 时安装。

## Consequences（后果）

- 需要一条 CI 流水线定期重建镜像，以纳入安全更新。
- genericcloud 使用的 cloud 内核可能缺少部分驱动（例如图形相关），必要时在黄金镜像中改装通用内核。
