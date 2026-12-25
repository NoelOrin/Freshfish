---
name: freshfish
description: Use when a repository contains .freshfish/, when asked to install or activate the Freshfish CLI (freshfish), or when a task needs file ownership, module responsibility, or the delivery gate before finishing.
---

# Freshfish

四层治理图（业务编排 → 业务 → 模块 → 代码）的 CLI。谁负责这个文件、这个模块干什么、交付前跑什么，都写在仓库的 `.freshfish/` 里。按需读取，不扫描源码或 AST。

定位是**仓库治理门控**：按图定位归属、在代码变更时提醒 agent 复核对应文档并要求 `confirm` 后才放行；不代替阅读文档、不做腐化评分、不托管 hook。

## 激活

在仓库根目录看 `.freshfish/` 是否存在：

- **存在**：优先用 PATH 里的 `freshfish`。没有二进制、但本仓库含 `cmd/freshfish/` 时执行 `go build -o ~/bin/freshfish ./cmd/freshfish`；临时使用也可以 `go run ./cmd/freshfish <命令>`。
- **不存在**：该仓库未接入治理图，按常规方式工作，不要在任务中途新建图。

所有命令都在仓库根目录执行：定义和索引都相对当前目录。

内置英文帮助：`freshfish help` 列出全部命令，`freshfish help <command>` 查看单个命令（`-h` / `--help` 等价）。

## 固定顺序

1. `freshfish locate <仓库相对路径>` → `code`、`module`、`business`。**先定位，再打开源码。** 一次要定位多个路径时用 `freshfish locate-many <path>...`：一次进程、一次解析，返回以路径为键的对象，未命中的值为 `null`。
2. `freshfish show <节点ID>` → 一次只读一个节点，按 `refs` 下钻到下一层。不要 `cat .freshfish/nodes/`，不要整读 `paths.json`。
3. `freshfish events` → 事件对应哪张编排；再 `show <编排ID>` 看步骤和通过/失败边。
4. `freshfish docs <base|--staged>` → 文档复核门控：对应代码变更且尚未确认复核时，输出 `docs`、`docNodes`（含 `owner`/`review`）与 `module`（含 `duty`/`boundary`）提醒并退出 `1`；确认后退出 `0`，用法或 git 错误退出 `2`。变更集从 `git merge-base <base> HEAD` 起算，`--staged` 只读 index。
5. **顺着提醒逐个检查并确认**：对每条 `reviews` 打开其 `docs` 绑定文档，结合 `docNodes` 的 `owner`/`review` 和 `module` 的 `duty`/`boundary` 判断文档是否需要更新；需要就改，不需要就保留原样。完成判断后运行 `freshfish confirm` 写确认记录，门控才通过；不做腐化评分，也不要求「碰过文档」。
6. `freshfish tests <base|--staged>` → 测试同步门禁：与 docs 共用变更集与非源码分类，绑定文档、绑定测试与任意 `_test.go` 都不算源码变更；`1` 表示缺少测试更新。
7. `freshfish refs` → 文档引用门禁：docs 声明路径必须存在、Markdown 链接可解析、无主路径被列出；`1` 表示有问题。
8. 复核完成后跑 `freshfish confirm` 写 `.freshfish/docs.lock.json`（commit + 摘要），这是 docs 门控放行的条件；`freshfish lock` 校验同一份确认记录，缺失或摘要变化退出 `1`。
9. 收尾前跑 `freshfish trigger <事件>`：`0` 通过，`1` 阻断，`2` 用法或配置/执行错误。失败时读 stderr 里那一步的命令输出，不要回头加载整张图。
10. 需要画图时才 `freshfish graph <事件>`。

源码只打开要改的那个文件；归属和职责由 `locate` / `show` 回答。`trigger` 会执行仓库声明的命令且不经 shell，只对可信仓库运行。

Git 协同：`docs/tests <base>` 的变更集从 `git merge-base <base> HEAD` 起算，`--staged` 只读 index；外部 hook 可直接调用 `freshfish docs --staged` 与 `freshfish tests --staged`，pre-push 可调 `freshfish trigger delivery.verify`。接入见 app/docs/guide/hooks.md（可选）。Freshfish 不安装、不托管 `.git/hooks`。

文档复核门控只提醒与确认：CLI 保证「只要对应代码改了，就把对应的文档与责任人信息交到 agent 手里，未确认即阻断」，不代替阅读文档内容，也不以文档文件是否改动作判定。

## 维护

- 模块职责变化：更新该模块节点的 `duty`、`boundary`，并同步 `summary`。
- 节点知识：每层都有必填知识字段（workflow `trigger`/`gate`、business `goal`/`accept`、module `duty`/`boundary`、code `entry`/`verify`、doc `owner`/`review`），`body` 可选，用来补长尾。
- 文档绑定：改动模块覆盖的代码时，把需要同步的文档写进对应 code 节点的 `docs`；测试绑定写到 `tests`；路径变化同样要重建索引。
- 验证工具提示：`code.tools` 只提示该范围可用的外部验证命令（通用命令行，不绑定具体执行者）；治理图只判定结果，验证实现交给外部工具。
- 路径或引用变化：`freshfish index > .freshfish/paths.json.tmp && mv .freshfish/paths.json.tmp .freshfish/paths.json`，再跑 `freshfish check`。
- 编排变化：`freshfish graph <事件> > .freshfish/<事件>.mmd.tmp && mv .freshfish/<事件>.mmd.tmp .freshfish/<事件>.mmd`。
- `paths.json` 和 `*.mmd` 是派生物，不手改；`check` 会拦缺失、断链、归属冲突、缺知识字段和过期索引。

## 安全约定

`trigger` 仅执行仓库声明且在 allowlist（`go`/`true`/`false`）内的命令，不经 shell；CI 的不可信 PR checkout 不执行交付门禁。所有 git 调用经 `gitContext` 固定工作树与 git 目录并隔离仓库钩子与 fsmonitor，纯图命令不依赖 git。细节见 README「安全与健壮性约定」。

## 退出码

| 码 | 含义 |
|---|---|
| 0 | 成功；触发流程到达通过终态 |
| 1 | 路径未命中、文档复核未确认、文档引用门禁有缺失或确认记录不符；触发流程阻断 |
| 2 | 用法错误、图定义非法、索引过期或命令执行失败 |

## 常见错误

| 错误 | 后果 |
|---|---|
| 先读源码再定位 | 上下文膨胀，绕过治理图 |
| 批量 cat 节点定义 | 违背按需读取，一次吞下整张图 |
| 跳过 trigger 就交付 | 变更未经门禁 |
| 改代码不改绑定文档 | `freshfish docs <base>` 退出 1 |
| 改代码不改绑定测试 | `freshfish tests <base>` 退出 1 |
| 手改 paths.json 或快照 | 下次 check 直接失败 |
