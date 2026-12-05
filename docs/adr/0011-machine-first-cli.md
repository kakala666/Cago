# CLI 以 Machine 名作为第一个参数

`cago <machine> [command...]` 是最常用的用法：`cago work` 进入名为 work 的 Machine，`cago work claude` 在其中执行 `claude`，`cago work <任意命令>` 执行任意命令。为了避免与子命令（`cago ls`、`cago create` 等）混淆，规则如下：

- 子命令优先；
- 预留一批保留字，Machine 不能用保留字命名；
- 始终提供无歧义的完整写法 `cago run <machine> -- <command>`，供脚本使用。

选择这种不太常见的 CLI 形态，是因为"进入某台 Machine 执行命令"是使用频率最高的操作，应该打字最少。

## Consequences（后果）

- 新增子命令时，必须检查它是否在保留字列表中；如果与用户已有的 Machine 撞名，该 Machine 仍可以通过完整写法访问，并且 CLI 会给出提示。
- Machine 名称不区分大小写，统一存为小写，只能包含小写字母、数字和 `-`，以字母开头；UI 中另有可以自由填写的显示名称。
