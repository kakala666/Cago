# 以 git subtree 方式基于 Lima 构建

Cago 的虚拟化引擎基于 Lima（Apache-2.0），以 `git subtree --squash` 并入 `third_party/lima`，**不修改其 Go 模块路径**，由根 `go.mod` 的 `replace` 指向本地目录。选择单仓库而非独立 fork 仓库，是为了让同时涉及 Cago 与 Lima 的改动能在一次提交中完成，并保留对 Lima 的完全控制；不改模块路径，是为了让同步上游（`git subtree pull`）时冲突最小。

## Consequences（后果）

- 对 Lima 的每一处改动都记录在 `third_party/lima/CAGO_PATCHES.md`，并尽量提交回上游以减少自维护补丁。
- 只有 Lima 适配层可以 import Lima 的包，见 `docs/ARCHITECTURE.md`。
- 本地另保留一份 Lima 的 fork 克隆，专用于向上游提交 PR。
