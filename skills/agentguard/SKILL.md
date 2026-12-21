---
name: agentguard
description: Use when a repository contains .agentguard/, when asked to install or activate the AgentGuard CLI (agentguard), or when a task needs file ownership, module responsibility, or the delivery gate before finishing.
---

# AgentGuard

四层治理图（业务编排 → 业务 → 模块 → 代码）的 CLI。谁负责这个文件、这个模块干什么、交付前跑什么，都写在仓库的 `.agentguard/` 里。按需读取，不扫描源码或 AST。

## 激活

在仓库根目录看 `.agentguard/` 是否存在：

- **存在**：优先用 PATH 里的 `agentguard`。没有二进制、但本仓库含 `cmd/agentguard/` 时执行 `go build -o ~/bin/agentguard ./cmd/agentguard`；临时使用也可以 `go run ./cmd/agentguard <命令>`。
- **不存在**：该仓库未接入治理图，按常规方式工作，不要在任务中途新建图。

所有命令都在仓库根目录执行：定义和索引都相对当前目录。

## 固定顺序

1. `agentguard locate <仓库相对路径>` → `code`、`module`、`business`。**先定位，再打开源码。**
2. `agentguard show <节点ID>` → 一次只读一个节点，按 `refs` 下钻到下一层。不要 `cat .agentguard/nodes/`，不要整读 `paths.json`。
3. `agentguard events` → 事件对应哪张编排；再 `show <编排ID>` 看步骤和通过/失败边。
4. `agentguard docs <base>` → 比对代码变更与 code 节点 `docs` 声明的文档；`1` 表示有代码节点缺少文档更新。
5. `agentguard refs` → 文档引用门禁：docs 声明路径必须存在、Markdown 链接可解析、无主路径被列出；`1` 表示有问题。
6. `agentguard stale` → 时效报告：列出绑定代码最后改动晚于文档的节点，只报告不阻断。
7. 确认文档后跑 `agentguard confirm` 写 `.agentguard/docs.lock.json`（commit + 摘要）；`agentguard lock` 校验确认记录，缺失或摘要变化退出 `1`。
8. 收尾前跑 `agentguard trigger <事件>`：`0` 通过，`1` 阻断，`2` 用法或配置/执行错误。失败时读 stderr 里那一步的命令输出，不要回头加载整张图。
9. 需要画图时才 `agentguard graph <事件>`。

源码只打开要改的那个文件；归属和职责由 `locate` / `show` 回答。`trigger` 会执行仓库声明的命令且不经 shell，只对可信仓库运行。

## 维护

- 模块职责变化：更新该模块节点的 `duty`、`boundary`，并同步 `summary`。
- 节点知识：每层都有必填知识字段（workflow `trigger`/`gate`、business `goal`/`accept`、module `duty`/`boundary`、code `entry`/`verify`、doc `owner`/`review`），`body` 可选，用来补长尾。
- 文档绑定：改动模块覆盖的代码时，把需要同步的文档写进对应 code 节点的 `docs`；路径变化同样要重建索引。
- 验证工具提示：`code.tools` 只提示该范围可用的外部验证命令（通用命令行，不绑定具体执行者）；治理图只判定结果，验证实现交给外部工具。
- 路径或引用变化：`agentguard index > .agentguard/paths.json.tmp && mv .agentguard/paths.json.tmp .agentguard/paths.json`，再跑 `agentguard check`。
- 编排变化：`agentguard graph <事件> > .agentguard/<事件>.mmd.tmp && mv .agentguard/<事件>.mmd.tmp .agentguard/<事件>.mmd`。
- `paths.json` 和 `*.mmd` 是派生物，不手改；`check` 会拦缺失、断链、归属冲突、缺知识字段和过期索引。

## 退出码

| 码 | 含义 |
|---|---|
| 0 | 成功；触发流程到达通过终态 |
| 1 | 路径未命中、文档未同步、文档引用门禁有缺失或确认记录不符；触发流程阻断 |
| 2 | 用法错误、图定义非法、索引过期或命令执行失败 |

## 常见错误

| 错误 | 后果 |
|---|---|
| 先读源码再定位 | 上下文膨胀，绕过治理图 |
| 批量 cat 节点定义 | 违背按需读取，一次吞下整张图 |
| 跳过 trigger 就交付 | 变更未经门禁 |
| 改代码不改绑定文档 | `agentguard docs <base>` 退出 1 |
| 手改 paths.json 或快照 | 下次 check 直接失败 |
