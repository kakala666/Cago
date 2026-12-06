# Cago

Cago 为开发者提供彼此隔离的 Linux 运行环境，用于运行 AI 编程工具与开发环境，让它们无法直接触及宿主系统。

> 术语约定：英文名为标准写法（代码、API、CLI、文档中一律使用），括号内为中文译名。

## 机器

**Machine**（机器）：
Cago 管理的一个隔离的 Linux 运行环境，拥有独立的系统、网络出口与配置，与宿主及其他 Machine 互相隔离。
_避免使用_：Sandbox（沙箱）、Environment（环境）、Instance（实例）、VM（虚拟机）

**Image**（镜像）：
Machine 启动所用的系统磁盘镜像，决定系统中预装了哪些软件。Cago 提供两种：Golden Image 与 Minimal Image。
_避免使用_：Base（基础盘）、Box

**Golden Image**（黄金镜像）：
预装了全部默认 Tool 的 Image，创建 Machine 时默认使用，开机无需联网安装任何东西。
_避免使用_：Full Image（完整镜像）、Default Image（默认镜像）

**Minimal Image**（最小镜像）：
只包含 Cago 运行所必需软件的 Image；Machine 需要的 Tool 都在首次开机时在线安装。
_避免使用_：Base Image（基础镜像）、Slim Image

**Tool**（工具）：
可以按名称和版本选择、装进 Machine 的一项软件，例如 Node.js、Bun、中文字体。已经满足的 Tool 不会重复安装；Golden Image 预装了默认的一组。
_避免使用_：Package（软件包，专指系统包管理器的包）、Component（组件）、Feature（功能）、Dependency（依赖）

**Template**（模板）：
一份可复用的 Machine 配置。从 Template 创建 Machine 时复制其配置，之后两者互不影响。
_避免使用_：Profile（配置档）、Preset（预设）

**Snapshot**（快照）：
Machine 在某一时刻的完整磁盘状态，可以回滚到该状态；不包含 Mount 进来的宿主目录。
_避免使用_：Checkpoint（检查点）、Backup（备份）

**Locale**（区域设置）：
Machine 的系统语言、时区与对应的字体包；时区默认跟随宿主。
_避免使用_：Language Settings（语言设置）、Region（地区）

## 智能体与身份

**Agent**（智能体）：
可以在 Machine 中安装和运行的 AI 编程工具，例如 Claude Code、Codex。Agent 既可以由 Cago 内置提供，也可以由用户自定义。
_避免使用_：代理（中文"代理"专指网络代理）、AI 工具、助手

**Identity**（身份）：
一组具名的、随 Machine 一起带入的配置与凭证，包括 Mount、SSH 密钥、git 配置、环境变量与启动脚本，通常对应某一个账号或身份。一台 Machine 最多绑定一个 Identity，一个 Identity 可以被多台 Machine 共用。
_避免使用_：Account（账号）、Credential Set（凭证集）、Profile（配置档）

**Secret**（机密）：
被标记为敏感的环境变量，例如 API Key，保存在宿主系统的凭据存储中，而不是普通配置里。
_避免使用_：Credential（凭证）、Token（令牌）

**Startup Script**（启动脚本）：
用户编写的脚本，在 Machine 每次启动时自动运行，可以属于 Identity 或 Machine。
_避免使用_：Boot Script、Hook（钩子）

**Provision Script**（初始化脚本）：
用户编写的脚本，只在 Machine 创建后运行一次，可以属于 Identity 或 Machine。
_避免使用_：Setup Script（安装脚本）、Init Script

## 文件

**Mount**（挂载）：
接入 Machine 的一个宿主目录，分为只读和读写两种。
_避免使用_：Share（共享）、Volume（卷）

**Workspace**（工作区）：
被标记为主工作目录的那个 Mount，是进入 Machine 与启动 Agent 时的默认目录。一台 Machine 最多有一个 Workspace。
_避免使用_：Project Dir（项目目录）

## 网络

**Egress**（出口）：
Machine 访问外部网络的方式，取值为 Direct（直连）、Proxy（全部流量强制经由指定代理，代理不可用即断网）或 Offline（完全不能访问外部网络）。
_避免使用_：Outbound（出站）、Network Mode（网络模式）

**Host Access**（宿主访问）：
允许 Machine 访问宿主上指定端口的网络服务，默认关闭。
_避免使用_：Loopback（回环）

**Port Forward**（端口转发）：
把 Machine 中的一个监听端口暴露到宿主上，默认自动建立，并且只对本机开放。
_避免使用_：Port Mapping（端口映射）、Expose（暴露）

## 安装

**Installation**（安装实例）：
一套独立运行的 Cago，由它的数据目录确定。不同数据目录下的 Installation 互不可见：各自的 Machine、Secret 与后台服务完全分开，例如测试使用的 Installation 不会触及日常使用的那一套。
_避免使用_：Instance（实例）、Profile（配置档）、Workspace（工作区，已另有含义）
