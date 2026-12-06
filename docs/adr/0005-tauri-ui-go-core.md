# 桌面界面用 Tauri，核心用 Go

核心（`cagod`、命令行、监管进程）用 Go，因为 Lima、gvisor-tap-vsock 和 macOS Virtualization.framework 的成熟绑定都在 Go 生态里。桌面界面用 Tauri，Rust 部分只做很薄的外壳（托盘、自动更新、拉起 `cagod`），业务全部通过 `cagod` 的 API 完成。

## 考虑过的方案

- **Wails**（Go 版的 Tauri）：可以只用一种语言，但生态和成熟度不如 Tauri。界面和核心之间本来就隔着 API，只用一种语言的好处有限。
- **Fyne / Gio**（纯 Go 原生界面）：做复杂的管理界面时，表现力和精致度不够。
