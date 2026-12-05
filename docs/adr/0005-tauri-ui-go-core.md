# 桌面 UI 使用 Tauri，核心使用 Go

核心（`cagod`、CLI、Supervisor）使用 Go，因为 Lima、gvisor-tap-vsock 以及 macOS Virtualization.framework 的成熟绑定都是 Go 生态。桌面 UI 使用 Tauri，Rust 部分只做很薄的外壳（托盘、自动更新、拉起 `cagod`），业务全部通过 `cagod` 的 API 完成。

## Considered Options（考虑过的方案）

- **Wails**（Go 版 Tauri）：可以只用一种语言，但生态与成熟度不如 Tauri。由于 UI 与核心之间已经隔着 API，单一语言的好处有限。
- **Fyne / Gio**（纯 Go 原生 UI）：做复杂管理界面时，表现力和精致度不足。
