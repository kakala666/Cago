# Machine 内统一使用固定用户名 `cago`

所有 Machine 内的默认用户都是 `cago`，家目录为 `/home/cago`，而不是像 Lima 默认那样沿用宿主的用户名。Template、Agent 定义、Identity 中的挂载目标都会写入 Machine 内的路径（例如 `~/.claude`、`/home/cago/...`），使用固定用户名后，这些路径在任何人的电脑上都完全一样，分享 Template 时不会因为用户名不同而失效。
