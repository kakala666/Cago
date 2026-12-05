# 常驻服务 + 本地 API 的进程架构

Cago 的核心是常驻服务 `cagod`，通过带版本号的本地 gRPC API（Windows 上走命名管道，macOS/Linux 上走 Unix socket）对外提供全部能力；CLI 与桌面 UI 都只是这个 API 的客户端。每台 Machine 在宿主侧由一个独立的 Supervisor 进程（`cago-supervisor`）负责运行时事务。这样做是为了让 Machine 的生命周期独立于 UI 与 CLI：关闭界面后 Machine 照常运行，CLI 与 UI 看到的是同一份状态。

## Consequences（后果）

- `api/cago/v1` 是对外契约，变更必须遵循版本演进规则。
- 业务逻辑不能写在 CLI 或 UI 里。
