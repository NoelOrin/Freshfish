---
name: freshfish
description: Use when a repository contains .freshfish/, when asked to install or activate the Freshfish CLI (freshfish), or when a task needs file ownership, module responsibility, or the delivery gate before finishing.
---

# Freshfish

四层治理图（业务编排 → 业务 → 模块 → 代码）的 CLI。谁负责这个文件、这个模块干什么、交付前跑什么，都写在仓库的 `.freshfish/` 里。按需读取，不扫描源码或 AST。

定位是**仓库治理门控**：按图定位归属、在代码变更时提醒 agent 复核对应文档与绑定测试并要求 `confirm` 后才放行；不代替阅读文档、不做腐化评分、不托管 hook；外部 hook 只触发 CLI 检测，具体策略交给 agent。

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
4. `freshfish docs <base|--staged|--auto>` → 文档复核门控：对应代码变更且尚未确认复核时，输出 `changedFiles`/`changedDocs`/`impactedBy`、`docs`、`docNodes`（含 `owner`/`review`）与 `module`（含 `duty`/`boundary`）提醒并退出 `1`；确认后退出 `0`，用法或 git 错误退出 `2`。变更集从 `git merge-base <base> HEAD` 起算，`--staged` 只读 index，`--auto` 按 `FRESHFISH_BASE` → 上游 `@{upstream}` → `config.baseRef` 解析基线（报告 `base` 为实际值）。
5. **顺着提醒逐个检查并确认**：对每条 `reviews` 打开其 `docs` 绑定文档，结合 `docNodes` 的 `owner`/`review` 和 `module` 的 `duty`/`boundary` 判断文档是否需要更新；需要就改，不需要就保留原样。完成判断后按点名方式运行 `freshfish confirm <code>...`（至少一个 code；可多个，自动去重排序；参数必须是 code 节点）写确认记录，门控才通过；不做腐化评分，也不要求「碰过文档」。
6. `freshfish tests <base|--staged|--auto>` → 测试复核门禁：与 docs 共用变更集。分类优先级为 docs 绑定 → tests 绑定 → 路径归属；没有 `*_test.go` 特判，被归属但未绑定的测试文件算源码变更（`changedFiles`），绑定测试文件变更计入 `changedTests`；`changedDocs`/`changedTests` 不传播，只有源码变更沿 `dependsOn` 反向边传播为下游的 `impactedBy`。对应 code 变更未确认时输出绑定测试与模块职责提醒并退出 `1`，`confirm <code>...` 后退出 `0`；不要求改测试文件。
7. `freshfish refs` → 文档引用门禁：docs/tests 声明路径必须存在、Markdown 链接可解析（扫描时跳过围栏代码块与行内代码；站点根 `/x` 仅在配置 `docsSiteRoot` 时解析）、无主路径（`unowned`）与未绑定到任何 `code.docs` 的 Markdown 文档（`unbound`）被列出；`1` 表示有问题。`.freshfish/config.json` 的 `ignore` 只收窄 refs 扫描（不影响归属、声明存在性与摘要）。新文档由 agent 决定归属与绑定策略（补 `paths`、doc 节点与 `docs` 绑定）后重建索引。
8. 复核完成后对涉及的 code 运行 `freshfish confirm <code>...`，写 `.freshfish/confirmations/<code>.json`（`version/commit/confirmedAt/digest`；摘要覆盖自身及 `dependsOn` 传递闭包的归属文件与自身 docs/tests 绑定，确认记录自身被排除），这是 docs 与 tests 门控放行的条件；`freshfish verify` 只读校验所有绑定 docs/tests 的 code，缺失或摘要变化退出 `1`（stderr 提示 `confirm <code>`），记录损坏退出 `2`。
9. 收尾前跑 `freshfish trigger <事件>`：`0` 通过，`1` 阻断（含步骤超时），`2` 用法/配置/执行错误（含未授权命令、启动失败、`dir` 非法）。失败时读 stderr 里那一步的命令输出，不要回头加载整张图。
10. 需要画图时才 `freshfish graph <事件>`。

源码只打开要改的那个文件；归属和职责由 `locate` / `show` 回答。`trigger` 直接执行 code 声明的命令、不经 shell，allowlist 只来自仓库外（内置 `go`/`true`/`false`、用户配置 `freshfish/config.json` 的 `allow`、`FRESHFISH_ALLOW`），仓库配置不能扩权；`dir`/`timeout` 由 code 节点声明，超时按步骤失败处理。只对可信仓库运行。

Git 协同：`docs/tests <base>` 的变更集从 `git merge-base <base> HEAD` 起算，`--staged` 只读 index，`--auto` 解析 `FRESHFISH_BASE` → 上游 → `config.baseRef`；外部 hook 可直接调用 `freshfish docs --staged`、`freshfish tests --staged` 与 `freshfish refs`，pre-push 可调 `freshfish trigger delivery.verify`（其 docs/tests 步用 `--auto`）。接入见 app/docs/guide/hooks.md（可选）。Freshfish 不安装、不托管 `.git/hooks`。

文档复核门控只提醒与确认：CLI 保证「只要对应代码改了，就把对应的文档与责任人信息交到 agent 手里，未确认即阻断」，不代替阅读文档内容，也不以文档文件是否改动作判定。

## 维护

- 模块职责变化：更新该模块节点的 `duty`、`boundary`，并同步 `summary`。
- 节点知识：每层都有必填知识字段（workflow `trigger`/`gate`、business `goal`/`accept`、module `duty`/`boundary`、code `entry`/`verify`、doc `owner`/`review`），`body` 可选，用来补长尾。
- 文档绑定：改动模块覆盖的代码时，把需要同步的文档写进对应 code 节点的 `docs`；测试绑定写到 `tests`；两个键都必须显式出现（没有就写空数组）；路径变化同样要重建索引。code 间依赖用 `dependsOn` 声明（B 依赖 A 时，A 的源码变更会传播到 B 的复核与摘要）。
- 验证工具提示：`code.tools` 只提示该范围可用的外部验证命令（通用命令行，不绑定具体执行者）；治理图只判定结果，验证实现交给外部工具。
- 路径或引用变化：`freshfish index > .freshfish/paths.json.tmp && mv .freshfish/paths.json.tmp .freshfish/paths.json`，再跑 `freshfish check`。
- 编排变化：`freshfish graph <事件> > .freshfish/<事件>.mmd.tmp && mv .freshfish/<事件>.mmd.tmp .freshfish/<事件>.mmd`；工作流每步必须显式写 `code`。
- `paths.json`、`*.mmd` 是派生物，`.freshfish/confirmations/*.json` 由 `confirm` 生成，都不手改；`check` 会拦缺失、断链、归属冲突、缺知识字段、缺 `docs`/`tests` 键和过期索引。仓库配置 `.freshfish/config.json` 只含 `ignore`/`docsSiteRoot`/`baseRef`，不能放命令授权。

## 安全约定

`trigger` 仅执行仓库外授权 allowlist 内的命令（内置 `go`/`true`/`false` ∪ 用户配置 `os.UserConfigDir()/freshfish/config.json` 的 `allow` ∪ 环境变量 `FRESHFISH_ALLOW`），不经 shell；仓库内 `.freshfish/config.json` 与节点定义不能增加授权。code 的 `dir` 必须是合法仓库路径，`timeout` 超时按步骤失败（blocked，退出 1），未授权命令/启动失败/`dir` 非法退出 2。CI 的不可信 PR checkout 不执行交付门禁。所有 git 调用经 `gitContext` 固定工作树与 git 目录并隔离仓库钩子与 fsmonitor，纯图命令不依赖 git。确认记录按 code 原子写入，且 `.freshfish/confirmations/` 从变更集与摘要中排除。细节见 README「安全与健壮性约定」。

## 退出码

| 码 | 含义 |
|---|---|
| 0 | 成功；触发流程到达通过终态 |
| 1 | 路径未命中、文档/测试复核未确认、文档引用门禁有缺失、`verify` 缺失/摘要不符，或触发流程阻断（含步骤超时） |
| 2 | 用法错误（含 `confirm` 无参或参数非 code）、图定义非法、索引过期、`--auto` 无基线、确认记录损坏，或命令执行失败/未授权 |

## 常见错误

| 错误 | 后果 |
|---|---|
| 先读源码再定位 | 上下文膨胀，绕过治理图 |
| 批量 cat 节点定义 | 违背按需读取，一次吞下整张图 |
| 跳过 trigger 就交付 | 变更未经门禁 |
| 改代码未确认文档复核 | `freshfish docs <base>` 退出 1 |
| 改代码未确认测试复核 | `freshfish tests <base>` 退出 1 |
| 新增 Markdown 未绑定 `docs` | `freshfish refs` 退出 1（`unbound`） |
| 手改 paths.json 或快照 | 下次 check 直接失败 |
