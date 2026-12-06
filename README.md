# Cago

为开发者提供彼此隔离的 Linux 机器，用来运行 AI 编程工具和开发环境，让它们无法直接触及宿主系统。

- 术语：[GLOSSARY.md](GLOSSARY.md)
- 架构：[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- 测试约定：[docs/TESTING.md](docs/TESTING.md)
- 决策记录：[docs/adr/](docs/adr/)

基于 [Lima](https://github.com/lima-vm/lima)（Apache-2.0），以 git subtree 形式并入 `third_party/lima`。
