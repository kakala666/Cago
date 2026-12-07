# 测试约定

Cago 采用测试驱动开发（TDD）：先写一个失败的测试，再写刚好让它通过的实现，然后重构。要让 TDD 坚持得下去，测试必须**快、不依赖真实环境、不依赖执行顺序**。本文是全体贡献者共同遵守的约定。

## 1. 测试分级

| 级别 | 范围 | 运行方式 | 速度 |
|---|---|---|---|
| 单元测试 | `domain`、`app`（注入假实现）、各适配层（使用 httptest、临时目录等） | `go test ./...`（默认） | 毫秒级 |
| 集成测试 | 真实启动 QEMU/Lima、真实的系统凭据存储等 | `go test -tags=integration ./...` | 分钟级 |
| 端到端测试（E2E） | `test/e2e/`，从命令行到机器的完整流程 | `go test -tags=e2e ./test/e2e/...` | 分钟级 |

- **默认的 `go test ./...` 只运行单元测试**，永远不启动虚拟机、不访问网络、不读写用户的真实配置目录和存储目录。
- 集成测试与 E2E 测试的文件以 `//go:build integration` 或 `//go:build e2e` 开头，在 CI 中必跑。
- `third_party/lima` 是独立的 Go 模块，不包含在根目录的 `go test ./...` 中。

## 2. 速度预算

- 完整的默认测试套件 `go test -shuffle=on -race ./...` 必须在 **60 秒内**完成。
- Go 默认就会并行：不同的包同时测试（并发数由 `-p` 控制，默认等于 CPU 核数）；同一个包内调用了 `t.Parallel()` 的测试也会并行执行。
- Go 会缓存测试结果，未改动的包直接复用上次结果；需要强制重跑时加 `-count=1`。
- 超出预算时，先用 `go test -json` 找出慢的测试，把它下放到假实现或纯函数层，而不是放宽预算。

## 3. 规则

1. **每个测试默认调用 `t.Parallel()`**。例外：使用 `t.Setenv` 的测试不能并行。
2. **不依赖执行顺序**：每个测试自己构造所需的数据；不使用全局可变状态，不共享 fixture。CI 和本地都用 `-shuffle=on` 随机打乱顺序。
3. **只构造需要的东西**：用带默认值的构造函数（例如 `newTestMachine(t, withEgress(...))`），只指定这个测试关心的字段。
4. **不访问网络**：需要 HTTP 时用 `net/http/httptest` 起本地服务；需要 gRPC 时用 `bufconn` 的内存连接。测 cagod 的客户端（命令行、界面的 Go 服务）时用 `internal/cagodtest`：它在测试进程里跑一个 cagod，服务层和应用层是真的，运行时是假的，经 `bufconn` 连接；depguard 只允许测试文件 import 它。
5. **不写 `time.Sleep`**：时间相关的逻辑用 `testing/synctest` 或注入时钟。
6. **文件系统**：用 `t.TempDir()`；只读场景可以用 `testing/fstest.MapFS`。例外是 Unix socket：它的路径最多约 104 字节，而 `t.TempDir()` 的路径带着测试名，在 macOS（临时目录本身约 50 字节）和 CI 的 Windows runner 上会超长。socket 放在 `os.MkdirTemp("", "cago")` 建的短目录里，并用 `t.Cleanup` 删除。
7. **用假实现（Fake），不用 Mock**（ADR-0012）：依赖通过接口注入，测试时换成手写的内存实现（例如 `internal/runtime/fake`）；断言**结果**（状态、返回值、错误），而不是"某个方法被调用了几次"。
8. **只测公开行为**：通过包的公开 API 测试，不为私有函数单独写测试。
9. **修 bug 先写复现测试**：先写一个能稳定复现问题的失败测试，再修复。
10. **始终带 `-race`**：检测数据竞争。

## 4. 常用写法

- **表格驱动测试**：用 `[]struct{...}` 列出用例，在循环中用 `t.Run` 生成子测试。
- **黄金文件**：输出较大的纯函数（例如 Cago 配置 → `lima.yaml` 的翻译）把预期结果保存在 `testdata/` 中比对；带 `-update` 参数运行时自动刷新预期文件，刷新后的变化必须在代码审查中逐一确认。
- **模糊测试**：解析与校验类函数（YAML、名称、代理地址）补充 `FuncFuzz` 测试，用 `go test -fuzz` 寻找边界情况。

## 5. 工具

| 用途 | 工具 |
|---|---|
| 测试框架 | 标准库 `testing` |
| 断言 | `gotest.tools/v3/assert`（与 Lima 一致） |
| 结构比较与差异输出 | `github.com/google/go-cmp/cmp` |
| 监听文件变化自动重跑（可选） | `gotestsum --watch` |

不引入 testify 或 mockgen 等 Mock 框架。

## 6. 常用命令

```bash
go test -shuffle=on -race ./...                  # 默认测试套件（提交前必跑）
go test -run TestValidateMachineName ./internal/domain/   # 只跑某个测试
go test -tags=integration ./...                  # 集成测试
go test -fuzz=FuzzParseMachineName ./internal/domain/      # 模糊测试
```
