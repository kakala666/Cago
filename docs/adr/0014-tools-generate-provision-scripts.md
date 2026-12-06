# Golden Image 与 Minimal Image 共用一套 Tool，Tool 生成 Provision Script

Golden Image 的软件版本不一定是用户要的，而只靠首次开机在线安装又会让每台 Machine 都慢、在 Offline 模式和国内网络下装不上。因此 Cago 同时提供两种 Image，并把"装什么"统一成 Tool：

- **Tool** 是内置（或用户自定义）的一段带参数的脚本，附带可选版本、是否以 root 运行、是否需要联网。脚本开头先检查是否已满足，满足即退出。
- 启动 Machine 时，Cago 按配置中的 `tools`（不写则为默认的一组）生成 Provision Script，排在用户自己的 Provision Script 之前一起执行。它沿用 Provision Script 的规则：内容不变只执行一次，配置改变（例如换了版本）则重新执行。
- **Minimal Image** 只含 Cago 运行所必需的软件（`rsync`、`sshfs`、`fuse3` 与 inotify 上限）。**Golden Image** 由 CI 在 Minimal Image 上执行全部默认 Tool 的脚本后打包得到，因此在 Golden Image 上默认 Tool 的脚本都会立即跳过，开机零下载；在 Minimal Image 上同样的脚本会真正安装，结果一致。
- 用户要的版本与 Image 中预装的不同时，Tool 替换它，不并存。

## Considered Options（考虑过的方案）

- **只用 Golden Image**：版本固定，用户想要别的版本或额外软件时只能自己写脚本。
- **只用初始化脚本在线安装**（不维护 Image）：每台 Machine 首次开机都要下载几百 MB；Offline 模式的 Machine 完全装不了；不同时间创建的 Machine 版本不一。
- **Tool 作为独立于 Provision Script 的安装机制**：两套执行顺序与重试规则，用户脚本也无法依赖 Tool 的结果。

## Consequences（后果）

- 需要一条 CI 流水线定期构建两种 Image（amd64 与 arm64），Golden Image 与 Minimal Image 出自同一份 Tool 脚本，不会走样。
- Offline 模式的 Machine 若需要联网安装、而 Image 未满足的 Tool，启动前即报错，而不是开机后安装失败。
- Agent 可以声明依赖的 Tool（例如 Claude Code 依赖 `node`），安装 Agent 前先确保该 Tool 就绪。
- 用户可以把 Minimal Image 加上自己的 Tool 组合当作可复现的环境；把装好的 Machine 存为本地 Image（"本机烘焙"）留待以后。
