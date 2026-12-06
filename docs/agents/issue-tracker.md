# Issue 跟踪：GitHub

本仓库的 issue 和 spec 都是 GitHub issue，一律用 `gh` 命令行操作。

## 约定

- **创建 issue**：`gh issue create --title "..." --body "..."`。多行正文用 heredoc。
- **查看 issue**：`gh issue view <编号> --json number,title,body,labels,comments`。
- **列出 issue**：`gh issue list --state open --json number,title,body,labels,comments --jq '[.[] | {number, title, body, labels: [.labels[].name], comments: [.comments[].body]}]'`，按需加 `--label` 和 `--state` 过滤。
- **把 issue 设为父 issue 的子 issue**：`gh issue create --parent <父编号> ...`，或者事后 `gh issue edit <父编号> --add-sub-issue <子编号>`（`gh` 2.94 起）。较旧的 `gh`：`gh api --method POST repos/<owner>/<repo>/issues/<父编号>/sub_issues -F sub_issue_id=<子 issue 的数据库 id>`（数据库 id 的取法见下文"阻塞"）。不支持子 issue 时，在子 issue 正文开头写 `Part of #<父编号>`。
- **评论**：`gh issue comment <编号> --body "..."`
- **加、去标签**：`gh issue edit <编号> --add-label "..."` / `--remove-label "..."`
- **关闭**：`gh issue close <编号> --comment "..."`

仓库从 `git remote -v` 推断；在克隆目录里运行时 `gh` 会自动识别。

## 把 PR 当作分诊对象

**以 PR 作为需求入口：否。**（如果本仓库把外部 PR 当作功能需求，改为"是"；`/triage` 会读取这个开关。）

设为"是"时，PR 和 issue 走同一套标签和状态，使用对应的 `gh pr` 命令：

- **查看 PR**：`gh pr view <编号> --comments`，差异用 `gh pr diff <编号>`。
- **列出待分诊的外部 PR**：`gh api --paginate 'repos/{owner}/{repo}/pulls?state=open' --jq '.[] | select(.author_association | IN("OWNER","MEMBER","COLLABORATOR") | not) | {number, title, author: .user.login, author_association, labels: [.labels[].name]}'`。
- **评论、标签、关闭**：`gh pr comment`、`gh pr edit --add-label`/`--remove-label`、`gh pr close`。

GitHub 的 issue 和 PR 共用一套编号，单写 `#42` 可能指其中任何一个：先用 `gh pr view 42` 判断，失败再用 `gh issue view 42`。

## 技能说"发布到 issue 跟踪"时

创建一个 GitHub issue。

## 技能说"取得相关的 ticket"时

按上文"查看 issue"读取。

## 寻路（wayfinder）操作

供 `/wayfinder` 使用。**地图**是一个 issue，各 **ticket** 是它的子 issue。

- **地图**：一个带 `wayfinder:map` 标签的 issue，正文包含 Notes、Decisions-so-far、Fog 三部分。`gh issue create --label wayfinder:map`。
- **子 ticket**：以 GitHub 子 issue 的方式挂在地图下（见上文"把 issue 设为父 issue 的子 issue"）。不支持子 issue 时，把它加进地图正文的任务列表，并在子 ticket 正文开头写 `Part of #<地图编号>`。标签：`wayfinder:<类型>`（`research`、`prototype`、`grilling`、`task`）。认领后指派给推进它的开发者。
- **阻塞**：使用 GitHub **原生的 issue 依赖关系**，这是界面上可见的标准表示。添加一条依赖：`gh api --method POST repos/<owner>/<repo>/issues/<子编号>/dependencies/blocked_by -F issue_id=<阻塞者的数据库 id>`。`<阻塞者的数据库 id>` 是数字形式的**数据库 id**（`gh api repos/<owner>/<repo>/issues/<n> --jq .id`），不是 `#编号`，也不是 `node_id`。GitHub 用 `issue_dependencies_summary.blocked_by` 报告仍未关闭的阻塞者，这是实时的门槛。不支持依赖关系时，在子 ticket 正文开头写一行 `Blocked by: #<n>, #<n>`。所有阻塞者都关闭后，ticket 才解除阻塞。
- **前沿查询**：列出地图下未关闭的子 ticket（`gh issue list --state open`，限定在地图的子 issue 或任务列表内），去掉还有未关闭阻塞者的（`issue_dependencies_summary.blocked_by > 0`，或 `Blocked by` 行里有未关闭的 issue）和已经有人认领的；按地图里的顺序取第一个。
- **认领**：`gh issue edit <n> --add-assignee @me`，作为本次会话的第一个写操作。
- **解决**：先 `gh issue comment <n> --body "<结论>"`，再 `gh issue close <n>`，然后在地图的 Decisions-so-far 里追加一条指向它的摘要和链接。
