# 以 git subtree 方式基于 Lima 构建

Cago 的虚拟化引擎基于 Lima（Apache-2.0），以 `git subtree --squash` 并入 `third_party/lima`，**不修改它的 Go 模块路径**，由根目录 `go.mod` 的 `replace` 指向本地目录。

选择单仓库而不是独立的 fork 仓库，是为了让同时涉及 Cago 和 Lima 的改动能在一次提交里完成，并对 Lima 保有完全的控制。不改模块路径，是为了同步上游（`git subtree pull`）时冲突最少。

## 后果

- 对 Lima 的每一处改动都在代码里标注 "(Cago)"，并逐条记录在 `docs/ARCHITECTURE.md` 第 4 节。通用的改进尽量提交回上游，以减少需要自己维护的补丁。
- 只有 Lima 适配层可以 import Lima 的包，见 `docs/ARCHITECTURE.md`。
- 本地另保留一份 Lima 的 fork 克隆，专门用来向上游提交 PR。
