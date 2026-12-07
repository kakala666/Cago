# 桌面界面用 Wails，核心用 Go

核心（`cagod`、命令行、监管进程）用 Go，因为 Lima、gvisor-tap-vsock 和 macOS Virtualization.framework 的成熟绑定都在 Go 生态里。桌面界面用 Wails v3：界面的后端也是 Go，只是 `cagod` API 的又一个客户端，和命令行一样只调用 `internal/client`，业务全部通过 `cagod` 的 API 完成。

这样界面不需要另一种语言的外壳，也不需要自己的通道：

- 连接 `cagod`、在后台启动它、提示版本不一致，都和命令行共用同一份代码（`internal/client`、`internal/platform`）。
- 原因代码的中英文文案由 Go 侧的 `internal/i18n` 翻译后交给前端，命令行和界面只有一份；界面自己的文案放在前端。
- 前端调用的 TS 类型由 Wails 从界面的 Go 服务生成，不另外维护。

## 考虑过的方案

- **Tauri**（原先的选择）：生态更大，但前端在 webview 里打不开命名管道或 Unix socket，社区也没有连接本地 gRPC 服务的现成方案，只能由 Rust 替前端转发每个调用；拉起 `cagod`、文案这些命令行已有的东西还要在 Rust 或 TS 里再做一份。当初不选 Wails 是因为它不够成熟，Wails v3 发布稳定版（v3.0.0，2026 年）后这个理由不再成立。
- **Fyne / Gio**（纯 Go 原生界面）：做复杂的管理界面时，表现力和精致度不够。

## 后果

- 界面是 Go 模块里的又一个入口，与命令行同样受分层规则约束：只调用 `client`，不碰适配层。
- 界面用系统自带的 webview（Windows 上 WebView2，Linux 上 WebKitGTK），各平台的渲染差异要实测。
- Linux 上 Wails 默认用 GTK4 和 WebKitGTK 6.0，并且要开 CGO：界面单独构建，不影响 `cagod`、命令行和监管进程的构建方式，但 CI 要装 GTK 的开发包。较老的发行版可能没有这些库。
- Wails v3 的稳定版很新，用户量也比 Tauri 小，M2 要尽早用真实界面暴露它的问题。
