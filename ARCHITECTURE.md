# Freshfish 架构说明

本文描述仓库当前的实现结构（对应 `release` 分支 HEAD）。内容以代码与 `.freshfish/` 定义为准，不引入未来设计。

## 一句话定位

Freshfish 是一个**仓库治理门控 CLI**：用仓库内的 `.freshfish/` JSON 描述「谁负责什么、代码改了要复核哪些文档与测试、交付前跑什么」，再由一个零依赖 Go 二进制通过 `locate / show / docs / tests / refs / confirm / verify / trigger` 等命令查询和执行。

设计原则：

- **图是唯一事实来源（SSOT）**：所有归属、绑定、编排都写在 `.freshfish/nodes/*.json`，索引与流程图是派生物。
- **按需读取**：Agent 先 `locate` / `show`，不整读节点目录，不扫描源码或 AST。
- **只提醒不代劳**：门禁只判定「是否复核/确认」，不判断文档或测试内容是否腐化。
- **单一二进制**：Go 标准库实现，无外部依赖；通过 npm 启动器分发预编译产物。

## 全景图

```
┌────────────────────────── 外部接入 ──────────────────────────┐
│ 人 / AI Agent（CLI） │ lefthook │ GitHub Actions │ skills/    │
└──────────────────────────────┬───────────────────────────────┘
                               ▼
┌────────────────────────── CLI 层 cmd/freshfish ───────────────┐
│ main.go      命令分发、参数校验、退出码 0/1/2                  │
│ help.go      命令元数据与内置英文帮助（不读治理图）            │
│ 图查询       events / show / locate / locate-many / index /   │
│              check / graph                                     │
│ 门禁         docs / tests / refs / verify                     │
│ 确认         confirm（按 code 写记录）                          │
│ 编排         trigger → internal/graph/workflow.go              │
│ 共享基础     sync.go（变更集分类、依赖传播、--auto 基线）        │
│              gitcontext.go（全部 Git 调用的唯一边界）          │
│              confirm.go（确认记录与摘要）                       │
│              allow.go（外部 allowlist）/ markdown.go（代码块）  │
└──────────────┬───────────────────────────────┬───────────────┘
               ▼                               ▼
┌──── 领域引擎 internal/graph ────┐   ┌──── 仓库与 Git 状态 ────┐
│ Node/Step 模型与校验             │   │ 工作树文件内容           │
│ Store（只读 .freshfish/）        │   │ git merge-base / staged  │
│ Build() → Index、Locator        │   │ HEAD / 文件全集 / remote │
│ Bindings()、Depends()、          │   └─────────────────────────┘
│ CodeModules()、Trigger()、Mermaid│
└──────────────┬──────────────────┘
               ▼
┌────────────────────── 数据层 .freshfish/ ─────────────────────┐
│ 源：events.json、config.json、nodes/*.json（28 个节点：         │
│     1 workflow / 8 business / 8 module / 8 code / 3 doc）        │
│ 派生：paths.json（路径索引）、delivery.verify.mmd（流程图）    │
│ 记录：confirmations/<code>.json（confirm 按 code 写入）        │
└───────────────────────────────────────────────────────────────┘
```

外围工程：`bin/` + `lib/` + `scripts/` 负责 npm 分发与发布元数据；`app/docs/` 是独立 VitePress 文档站；`eval/` 是开发期性能基准；`test/` 是 npm 侧 Node 测试；`skills/freshfish/` 是给外部 Agent 的技能说明。

## 目录与模块

| 路径 | 职责 |
|---|---|
| `internal/graph/` | 领域引擎：节点模型、单节点校验、跨节点构索引、路径归属、绑定表、编排执行、Mermaid 生成。纯内存 + `fs.FS`，不调 Git、不读源码。 |
| `cmd/freshfish/` | CLI 与门禁：命令分发、帮助、Git 边界、变更集分类与依赖传播、docs/tests/refs/confirm/verify、外部 allowlist 与 trigger 进程执行。 |
| `.freshfish/` | 治理图数据（源 + 派生 + 确认记录）。 |
| `bin/freshfish.js`、`lib/target.js` | npm 启动器：解析平台到 `bin/targets/<os>-<arch>/` 下的预编译二进制并转发信号与退出码。 |
| `scripts/` | `assemble-binaries.js` 组装 CI 产物进 npm 包；`release-meta.js` 判定 tag 发布分流（rc / latest）。 |
| `app/docs/` | VitePress 文档站包；`governance.data.ts` 构建时读取 `.freshfish/nodes` 生成四层模型表。 |
| `eval/` | `bench-cli.sh` / `bench-scale.sh` 与 `eval/bench.go`：只读命令延迟与合成图规模基准。 |
| `skills/freshfish/` | 外部 Agent 使用约束（先 locate、再 show、收尾 trigger）。 |
| `test/` | npm 启动器与发布脚本的 Node 测试。 |
| `.github/workflows/` | `build.yml`（测试 + 6 平台构建 + tag 发布）、`docs.yml`（正式版 tag 部署文档站）。 |

## 数据层：`.freshfish/`

### 源文件

- `events.json`：事件名 → workflow 节点 ID 的映射（至少一个事件）。
- `config.json`：可选仓库配置（严格解码，未知字段拒绝），字段为 `ignore`、`docsSiteRoot`、`baseRef`；缺失视为空配置。**不能**包含执行授权（`allow` 等字段会被拒绝）。
- `nodes/<id>.json`：每个节点一个文件。节点 ID 仅允许 `[a-z0-9.-]`，长度 ≤ 80，单文件 ≤ 65536 字节；JSON 严格解码（禁止未知字段与尾随内容）。

### 五类节点

| kind | 必填知识字段 | 结构字段与约束 |
|---|---|---|
| `workflow` | `trigger`、`gate` | `start` + `steps`；步骤图必须从 `start` 可达全部步骤、无环，终态只能是 `passed` / `blocked`；每步声明 `business`、`code` 与 `pass` / `fail` 后继。`code` 必须存在、`kind=code`、属于该步 business 对应 module 的 `refs`，且 `command` 非空。 |
| `business` | `goal`、`accept` | 恰好一个 `refs[0]` 指向 module；不能声明 paths/command/steps。 |
| `module` | `duty`、`boundary` | `refs` 为 1–128 个 code（1:N）；一个 code 只能被一个 module 拥有，重复或无主在 `Build` 报错。 |
| `code` | `entry`、`verify` | 必须有非空 `paths`（1–128 项），并**显式包含 `docs` 与 `tests` 两个键**（空数组合法，表示作者决定不绑定）；`command` 可省略，但被 workflow 步骤引用时必须非空，`argv[0]` 必须是裸命令名；可选 `dependsOn`（code ID 列表，不能是自身、无重复、引用必须存在）、`dir`（合法仓库相对路径）、`timeout`（正的 Go duration）、`tools`（≤64 项，每项 ≤256B，仅提示）。 |
| `doc` | `owner`、`review` | 必须有 `paths` 与 `refs`（每个 ref 指向 code）；不参与编排链，用于把文档路径挂到 code 归属上。 |

通用限制：`summary` 非空且 ≤2048B；各知识字段非空且 ≤4096B；`body` 可选且 ≤16384B；`refs` / `steps` / `paths` / `command` / `docs` / `tests` / `dependsOn` 各 ≤128 项。**其他层级的知识字段不能出现在当前节点上**（校验会直接拒绝）。

### 派生与记录

- `paths.json`：`freshfish index` 从全部 code 节点 `paths` 生成；`check` 重算并与现有文件逐项比对，不一致即拒绝（退出 2）。不手改。
- `delivery.verify.mmd`：`freshfish graph delivery.verify` 生成的 Mermaid 快照；测试 `TestStoredDeliveryDiagram` 校验其不陈旧。
- `confirmations/<code>.json`：`freshfish confirm <code>...` 按 code 原子写入的复核记录，结构为 `{version:1, commit, confirmedAt, digest}`，`digest` 形如 `sha256:<hex>`。`commit`、`confirmedAt` 仅作审计，不参与判定；摘要才是放行依据。记录文件从变更集与摘要计算中排除。

## 领域引擎：`internal/graph`

### Store 与校验

- `Store{FS fs.FS}` 指向 `.freshfish/` 只读文件树；CLI 用 `os.OpenRoot(".")` 再 `OpenRoot(".freshfish")` 构造，路径逃逸被隔离。
- `Node(id)` 读取并做**单节点校验**（字段、上限、必填 `docs`/`tests` 键、知识字段归属、flow 结构、`dependsOn`/`dir`/`timeout` 合法性）。
- `Build()` 并发读取全部节点（并发度 `min(GOMAXPROCS, 节点数)`，按 id 顺序回收保证错误确定），先校验仓库 `config.json`，再做**跨节点校验**：事件指向 workflow、workflow.step.business 为 business 且 `step.code` 属于该 business module 的 `refs`、`step.code` 存在且为带 `command` 的 code、business.refs[0] 为 module、module.refs 中每个 code 只能有一个 owning module、code 的 `dependsOn` 均为 code、doc.refs 均为 code；随后生成 `Index` 与 `Bindings` 所需数据。
- `Depends()` 返回每个声明了 `dependsOn` 的 code → 依赖 code 列表；`CodeModules()` 返回 code → 拥有它的 module（由 module `refs` 构建）。

### Index、Pattern 与 Locator

- `Index` 的 key 是 code 节点声明的原始路径（目录保留结尾 `/`），value 为 `{code, module, business[]}`（business 来自通过 module 关联的全部 business，排序）。`paths.json` 仍存这份原始索引；glob 在读取索引后由 `graph.CompilePattern` 编译。
- 路径语法：无通配符且以 `/` 结尾为目录前缀；无通配符且不以 `/` 结尾为精确文件；`*` 匹配任意非 `/` 序列，`?` 匹配单个非 `/` 字符，`**` 匹配任意序列（可跨 `/`），`**/` 可匹配零层目录；整串锚定。
- `NewLocator(idx).Locate(p)` 的归属优先级：**精确文件 > 最长目录前缀 > glob**；glob 之间先比字面字符数，再比 pattern 长度，再按 pattern 字典序取先者。`Locate`/`LocateKey` 对非法 `RepoPath`（如 `../x`）返回未命中。
- doc 节点 `paths` 会回溯到对应 code 的索引项并把 doc ID 追加到 `Match.Docs`；doc 路径若找不到 code 归属，`Build` 报错。
- 不同 code 声明完全相同的 pattern 属于归属冲突，`Build` 报错；其他重叠合法，由优先级决定所有者。

### Bindings

`Store.Bindings()` 一次遍历节点目录，返回 `docs: code → 绑定文档路径` 与 `tests: code → 绑定测试路径` 两个 map。code 节点必须显式出现 `docs`、`tests` 键；只有非空绑定才会进入对应 map（空数组表示显式无绑定）；`reviewBindings` 把同一 code 的两类绑定合并，供摘要与确认读取使用。

### 编排执行

- `Trigger(ctx, event, run)`：解析事件 → workflow，按 `start` 沿步骤图执行。每个步骤只解析**实际走到**的链路：`workflow.steps[id].business` → business 的 module，再取显式的 `step.code`（不再经 module.refs[0] 隐式取唯一 code），解析其 `command`、`dir`、`timeout` 后以 `RunSpec{Step, Argv, Dir, Timeout}` 交给回调 `run` 执行。
- 回调返回成功沿 `pass` 边走，失败沿 `fail` 边走；到达 `passed` 返回 `"passed"`，到达 `blocked` 返回 `"blocked"`。节点按 ID 在本次运行内缓存（同一节点可被多个步骤复用）。
- `command` 在 CLI 侧经 `effectiveAllowlist()` 校验：内置 `{go, true, false}` ∪ 用户配置 `os.UserConfigDir()/freshfish/config.json` 的 `allow`（严格解码，未知字段拒绝）∪ `FRESHFISH_ALLOW`（逗号分隔、trim、忽略空项）；每项必须是合法裸命令名。仓库配置（`.freshfish/config.json` 与节点）不能扩权。直接 `exec.CommandContext`，**不经 shell**；`cmd.Dir=dir`，子进程 stdout/stderr 都汇入 stderr，stdout 只保留终态 JSON。
- 超时（`timeout>0` 时的单步 deadline）杀进程并按步骤失败处理：打印 `step <id>: timeout`，沿 `fail` 边得到 `blocked`（退出 1）；普通非零退出也是步骤失败；未授权命令、可执行文件缺失、`dir` 无效或不存在、外部信号取消返回执行错误（退出 2）。
- `Mermaid(event)` 只渲染 workflow 自身（步骤节点、pass/fail 边），不展开 business/module/code。

## CLI 层：`cmd/freshfish`

入口 `run(args, stdout, stderr)` 统一处理帮助（`help`、`-h`、`--help`、`<command> --help`）与参数 arity（由 `help.go` 的命令表定义），再分发子命令。

### 退出码契约

| 码 | 含义 |
|---|---|
| `0` | 成功；门禁通过；`trigger` 到达 `passed`。 |
| `1` | `locate` 无归属；`docs`/`tests` 复核未确认；`refs` 有缺失/断链/无主路径/未绑定 Markdown；`verify` 记录缺失或摘要变化；`trigger` 到达 `blocked`（含步骤超时）。 |
| `2` | 用法错误（含 `confirm` 无参数或参数不是 code 节点）、图非法、配置/索引过期、确认记录损坏、`--auto` 无法解析基线、Git/命令执行错误（含未授权命令、启动失败、`dir` 非法）。 |

### 命令分组

| 组 | 命令 | 说明 |
|---|---|---|
| 图查询 | `events` `show <id>` `locate <path>` `locate-many <path>...` `index` `check` `graph <event>` | 只读 `.freshfish/`，不依赖 Git，不启动子进程。 |
| 复核门禁 | `docs <base\|--staged\|--auto>` `tests <base\|--staged\|--auto>` | 基于共享变更集输出复核清单（含 `changedFiles`/`changedDocs`/`changedTests`/`impactedBy`）并读取按 code 的确认状态。 |
| 引用门禁 | `refs` | 校验 docs/tests 声明路径存在、Markdown 链接可解析（跳过代码块/行内代码，站点根按 `docsSiteRoot` 解析）、无 code 归属（`unowned`）与未绑定到任何 `code.docs` 的 Markdown 文档（`unbound`）；`ignore` 只收窄扫描集。 |
| 确认记录 | `confirm <code>...` `verify` | `confirm` 必须点名至少一个 code（去重排序，参数必须是 code 节点），按 code 原子写 `.freshfish/confirmations/<code>.json`；`verify` 只读校验所有绑定 docs/tests 的 code，缺失或摘要变化退出 1、记录损坏退出 2。 |
| 编排 | `trigger <event>` | 执行 event 对应 workflow；allowlist 来自仓库外（内置 + 用户配置 + `FRESHFISH_ALLOW`）。 |

## 门禁子系统

### 共享变更集（`sync.go`）

`loadChangeScope(ctx, s, stderr, base, changed)` 是 docs 与 tests 共用的分类入口：

- `<base>`：`gitChanged` 取 `git diff --merge-base <base> --no-renames --name-only` 加上未跟踪文件（`git ls-files --others --exclude-standard`）；`.freshfish/confirmations/` 下的确认记录在两条变更集路径都被 `filterGenerated` 过滤（`gitFiles` 全量文件集不过滤，摘要内部再跳过）。
- `--staged`：`stagedChanged` 只读 index（`git diff --cached`）。
- `--auto`：`resolveBase` 依次取 `FRESHFISH_BASE`（trim 后非空；纯空白视为未设置）、`gitUpstream`（`git rev-parse --abbrev-ref --symbolic-full-name @{upstream}`）、`config.baseRef`；都不可用退出 2。报告 `base` 字段写解析后的实际基线；显式 base 原样使用，其他以 `-` 开头或空的参数报 `invalid base`。
- **分类优先级**（逐文件）：命中某 code 的 `docs` 绑定 → `ChangedDocs[code]`；否则命中 `tests` 绑定 → `ChangedTests[code]`；否则被 `Locator` 归属 → `ChangedFiles[code]`。没有 `*_test.go` 特判：被归属但未绑定的测试文件计入 `ChangedFiles`。一个路径被多个 code 绑定时分别计入每个 code；列表排序去重。
- **依赖传播**：`ChangedFiles` 的种子 code 沿 `dependsOn` 反向边 BFS（visited 初始含种子，环路终止，种子不把自己列入 `impactedBy`），每个下游 code 得到排序去重的 `ImpactedBy`。只有源码变更种子传播；`ChangedDocs`/`ChangedTests` 不传播。
- `changeScope` 携带实际 `Base`、`Changed`、`ChangedSet`、`Locator`、`DocBindings`、`TestBindings`、`Depends`、`Modules`、`ChangedFiles`、`ChangedDocs`、`ChangedTests`、`ImpactedBy`。

### Git 单一网关（`gitcontext.go`）

全部 Git 调用经 `gitContext`：

- `resolveGit` 固定 `--show-toplevel` 与 `--absolute-git-dir`；每次调用都带 `-c core.hooksPath=<devnull> -c core.fsmonitor=false -c core.quotePath=false` 与 `GIT_OPTIONAL_LOCKS=0`，并显式指定 `--git-dir` / `--work-tree` 与 `Dir`。
- 按当前目录按进程缓存解析结果；错误包装为 `git <subcmd>: <message>`。
- 纯图命令完全不调用 Git；`.freshfish/` 的读取也不经 Git。

### `docs` 复核门控（`docs.go`）

- 对声明了非空 `docs` 的 code 节点，当 `changedFiles`、`changedDocs`、`impactedBy` 任一非空时生成 `reviews`：`code`、`changedFiles`、`changedDocs`、`impactedBy`（omitempty）、`docs`、`docNodes`（从 `doc` 节点取 `summary`/`owner`/`review`）、`module`（按 code→module 映射取 `duty`/`boundary`，不再依赖变更文件位置）、`confirmed`。
- `confirmed` 来自 `confirmedByRecords`：对变更集涉及的所有 code（`ChangedFiles`/`ChangedDocs`/`ChangedTests`/`ImpactedBy` 的并集）按摘要算法计算并读取 `.freshfish/confirmations/<code>.json`；记录缺失或摘要不符为 `false`，记录损坏直接退出 2。
- 未确认项在 stderr 打印提醒与确认提示（`复核后运行 freshfish confirm 通过门禁`），进程退出 1；全部已确认退出 0；stdout 始终输出 `{"base","changed","reviews":[...]}`。

### `tests` 复核门禁（`tests.go`）

与 `docs` 同一套「提醒 + 确认」契约：共用变更集、分类与依赖传播；对声明了非空 `tests` 的 code，在 `changedFiles`、`changedTests`、`impactedBy` 任一非空时生成 `reviews`：`code`、`changedFiles`、`changedTests`、`impactedBy`（omitempty）、`tests`、`module`、`confirmed`。`confirmed` 同样来自 `confirmedByRecords`；摘要覆盖该 code 及其 `dependsOn` 传递闭包的归属文件、自身绑定文档与绑定测试。未确认项在 stderr 提醒（`请复核对应测试是否需要更新`）并退出 1，`confirm <code>...` 后退出 0；stdout 输出 `{"base","changed","reviews":[...]}`。**不要求测试文件进入变更集**，是否修改测试由 agent 复核后决定；但 owned 且未绑定的测试文件本身属于源码变更，会进入 `changedFiles`。

### `refs` 引用门禁（`refs.go`）

- 文件全集来自 `git ls-files --cached --others --exclude-standard -z`，过滤空值与已从工作树删除的文件；声明存在性校验（docs/tests 绑定）使用未被 ignore 的工作树存在集合 `presentAll`，不受 `ignore` 影响。
- 仓库配置 `ignore`（≤128 个 glob，经 `CompilePattern` 编译）只从 `unowned`、`unbound` 与 Markdown 链接扫描的 `all` 集合中排除路径；`docsSiteRoot` 为合法仓库路径时，以 `/` 开头的站点根链接解析为 `<docsSiteRoot>/<path>`（无扩展名补 `.md`），未配置则跳过站点根链接。
- Markdown 匹配前先经 `stripMarkdownCode`：跳过围栏代码块（行首可选空白后的 ```` ``` ```` 或 `~~~`，同字符围栏结束，支持任意长度 ≥3）与围栏外行内代码 span（含多反引号），围栏行与内容以空行替代。
- 校验：全部 `docs` 声明路径存在；全部 `tests` 声明路径存在；Markdown 中指向本仓的链接可解析（相对路径、`#`/`?` 截断、站点根路径、`github.com` 的 `blob|tree/<branch>/<path>` 链接在 slug 匹配或未知时校验）；`isSafeRepoPath` 拒绝越界路径。
- 列出无 `Locator` 归属的文件（`unowned`）；列出所有未出现在任何 code 节点 `docs` 绑定中的 `.md` 文件（`unbound`）——新文档由此进入检测视野，由 agent 决定归属与绑定策略（补 `paths`、doc 节点与 `docs` 绑定，再重建索引）。
- 有 `issues`、`unowned` 或 `unbound` 即退出 1；报告含 `files`（ignore 后的扫描文件数）、`links`、`issues`、`unowned`、`unbound`。
- 只读文本链接，不做 AST/锚点检查。

### `confirm` / `verify` 确认记录（`confirm.go`）

- `confirm <code>...`：至少一个参数；每个参数必须是存在且 `kind=code` 的节点，否则退出 2，且任何参数非法时不写任何记录。参数去重排序后，以 `gitFiles`（cached + untracked）为文件集，逐 code 计算摘要并原子写入 `.freshfish/confirmations/<code>.json`（同目录临时文件 + fsync + rename）；stdout 输出 `{"confirmed":[按字典序]}`。`reviewBindings(docs, tests)` 合并同一 code 的两类绑定，一份记录同时覆盖文档与测试复核。无参是用法错误（退出 2）。
- 摘要算法：对 code B 取 `{B} ∪ dependsOn 传递闭包`内所有 code 的归属文件（`Locator` 命中且不属于确认记录路径），加上 B 自身的 `docs` 与 `tests` 绑定路径，去重排序；逐文件按 `path\0长度\0内容\0` 喂入 sha256，工作树中已不存在的文件跳过；结果为 `sha256:<hex>`。
- `verify`：对每个 `docs` 或 `tests` 非空的 code 重算摘要并读取记录；缺失记 `missing confirmation`、摘要不符记 `digest changed`，stdout 为 `{"checked":N,"issues":[{"code","reason"}]}`，stderr 逐行提示 `run freshfish confirm <code>`；有问题退出 1。记录非 JSON、含未知字段/尾随内容、`version != 1` 或 digest 非法时退出 2（损坏记录不会被当作未确认或通过）。`verify` 只读，不写文件。
- 确认按 code 局部写入，没有全局快照，`confirm` 也不接受无参调用；任何被覆盖文件（闭包内 code 的归属文件、自身绑定文档或测试）变化都会使该 code 摘要漂移，直到重新 `confirm <code>`。

## 编排：`workflow.delivery`

当前唯一事件是 `delivery.verify` → `workflow.delivery`，步骤链：

```
validate → docs(--auto) → tests(--auto) → refs → verify → test → passed
             └────── 任一步 fail → blocked ──────┘
```

| step | business | module | code | 实际执行命令 |
|---|---|---|---|---|
| `validate` | `business.validate-graph` | `module.graph` | `code.graph` | `go run ./cmd/freshfish check` |
| `docs` | `business.docs-sync` | `module.docs` | `code.docs` | `go run ./cmd/freshfish docs --auto` |
| `tests` | `business.docs-tests` | `module.docs-tests` | `code.docs-tests` | `go run ./cmd/freshfish tests --auto` |
| `refs` | `business.docs-refs` | `module.docs-refs` | `code.docs-refs` | `go run ./cmd/freshfish refs` |
| `verify` | `business.docs-lock` | `module.docs-lock` | `code.docs-lock` | `go run ./cmd/freshfish verify` |
| `test` | `business.validate-cli` | `module.cli` | `code.cli` | `go test -count=1 ./...` |

`trigger` 输出终态 JSON 字符串（`"passed"` / `"blocked"`），`blocked` 映射退出码 1；步骤内命令输出全部透传到 stderr。步骤的 `dir`/`timeout` 与 allowlist 见「领域引擎 → 编排执行」。

## 接入点与外围

- **外部 hook → CLI 检测 → Agent 策略（`lefthook.yml`）**：hook 本身不做判断，只触发 `freshfish` 检测并按其退出码阻断；CLI 输出待复核清单或待处理问题（`unowned`/`unbound` 文档、`changedDocs`/`changedTests`/`impactedBy`），由 agent 决定后续策略（复核并 `confirm <code>...`、为新文档补归属与绑定、重建索引）。`pre-commit` 跑 `go run ./cmd/freshfish docs --staged`、`tests --staged` 与 `refs`；`pre-push` 跑 `go run ./cmd/freshfish trigger delivery.verify`（其 docs/tests 步为 `--auto`）。仅本仓库开发配置，不随 npm 包分发；Freshfish 本身不安装/托管 hook。
- **GitHub Actions（`.github/workflows/build.yml`）**：
  - `test` job：PR 上运行 `freshfish docs "$BASE_SHA"`、`freshfish tests "$BASE_SHA"`（`BASE_SHA` 由 env 显式传入）与 `freshfish refs`；push 到 `release` / `dev-*`、tag 运行 `trigger delivery.verify`。Delivery verify 步骤把 `github.event.before` 写入 `FRESHFISH_BASE`（仅当它非空且不是 40 个 0；空/全零时不导出，由 `--auto` 回退到上游或 `config.baseRef`），`trigger` 子进程继承该环境变量，其 docs/tests 步即以该基线运行。
  - `build` job：6 个平台（linux/darwin/windows × amd64/arm64）交叉编译。
  - `release` job：tag 需位于 `origin/release`；组装 npm 包、跑 `npm test`、`npm pack --dry-run`，发布 GitHub Release 与 npm（`vX.Y.Z-rc.N` 走 `rc` dist-tag 且为 prerelease；正式版走 `latest`）。
- **npm 分发**：`bin/freshfish.js` 通过 `lib/target.js` 解析平台 → 启动 `bin/targets/<target>/freshfish(.exe)`；转发 SIGINT/SIGTERM 给子进程，退出时保留退出码或按信号重新触发。
- **文档站**：`app/docs/` 独立 VitePress 工程，内容页指向 README / AGENTS / skills / `.freshfish/` 真实定义；`docs.yml` 在正式版 tag 时部署 GitHub Pages。
- **测试与基准**：`cmd/freshfish/*_test.go`、`internal/graph/graph_test.go` 用 `t.Chdir` 在临时仓库跑真实 CLI（不 mock 文件系统）；`eval/` 只读基准；`test/*.test.js` 覆盖 npm 启动器与发布分流。

## 安全与健壮性不变量

- 文档链接只接受仓库内路径；拒绝路径穿越、绝对路径与跨仓链接（`isSafeRepoPath` / `RepoPath`）；站点根链接仅在 `docsSiteRoot` 配置时解析，链接扫描跳过代码围栏与行内代码。
- `confirm` 按 code 原子写入 `.freshfish/confirmations/<code>.json`；摘要覆盖依赖闭包归属文件与自身绑定文档/测试，覆盖内容变化使记录失效；确认记录从变更集与摘要排除；`verify` 只读且损坏记录退出 2。
- `trigger` 执行的 argv 必须在仓库外授权的 allowlist（内置 `go`/`true`/`false`、用户配置 `freshfish/config.json`、`FRESHFISH_ALLOW` 的并集）内，不经 shell；仓库配置不能扩权；`dir` 必须是合法仓库路径，`timeout` 超时按步骤失败（blocked，退出 1），启动错误退出 2；不可信 PR checkout 不运行交付门禁。
- 所有 Git 调用集中在一个 `gitContext`，隔离仓库 hooks、fsmonitor 与配置影响；纯图命令不调用 Git。
- npm 启动器转发 Ctrl-C / SIGTERM 并保留退出码。
- `Store` 仅打开 `.freshfish/` 子根，图读取不能越界到仓库其他路径。

## 已知缺口与约束

1. **CI PR 阶段不跑完整交付门禁**：PR 上只运行 docs、tests、refs 三个检测门禁；`verify` 与 `go test ./...` 只在 push / tag 的 `trigger` 里跑（PR 不可信 checkout 不执行交付门禁）。
2. **`--auto` 基线在无 upstream、无 `FRESHFISH_BASE`、无 `baseRef` 时无法解析**：此时 docs/tests 退出 2；CI push/tag 由 workflow 导出 `FRESHFISH_BASE`（全零 SHA 不导出），本地 pre-push 依赖当前分支 upstream 或 `config.baseRef`。已提交且基线为空的干净 HEAD 仍可能得到空变更集，此时由按 code 的 `verify` 记录与 `refs` 兜底。
3. **确认是按 code 的局部记录**：`confirm` 必须点名 code，只更新指定 code 的 `.freshfish/confirmations/<code>.json`；摘要含该 code 的 `dependsOn` 闭包，因此闭包内任一归属文件变化都会让该 code 失效。`verify` 只覆盖绑定了 docs 或 tests 的 code；未绑定任何文档/测试的 code 不产生确认要求（但它的源码变更仍可能通过依赖传播影响下游）。
4. **`unbound` 检测是仓库级约束**：所有 Markdown 文档都必须绑定到至少一个 code 节点的 `docs`；未绑定即被 `refs` 阻断，由 agent 决定归属与绑定策略（`paths`、doc 节点、`docs` 列表），CLI 不替 agent 选。`ignore` 可把第三方目录（如 `vendor/**`）排除出该扫描，但不影响声明存在性与摘要。
5. **性能特征**：门禁耗时主要是进程启动与串行 Git 子进程，各入口用 `go run` 调用还会叠加 Go 工具链启动开销；摘要计算随归属文件总字节线性增长，共享绑定文档会被每个绑定 code 重复读取。具体毫秒数以 `eval/` 基准（`go run ./eval cli`）实测为准。
6. **模块与步骤的建模**：business 仍恰好对应一个 module；module 已支持 1:N 个 code，workflow 每步显式选择一个 code。docs 与 tests 目前仍拆为 `module.docs`/`code.docs` 与 `module.docs-tests`/`code.docs-tests`，因为二者职责、绑定与命令不同；同一 module 拥有多个 code 时，workflow 步骤必须显式写出 `code`，不能再隐式取 `module.refs[0]`。

## 维护入口

- 改节点定义：编辑 `.freshfish/nodes/<id>.json`（code 必须显式写 `docs`/`tests` 键）→ `go run ./cmd/freshfish index > .freshfish/paths.json.tmp && mv .freshfish/paths.json.tmp .freshfish/paths.json` → `go run ./cmd/freshfish check`。
- 改编排：同步重新生成 `.freshfish/delivery.verify.mmd`（步骤需带 `code`）。
- 改代码后的交付流程：`docs --auto`（或 `HEAD`/`--staged`）与 `tests --auto` 复核绑定文档/测试 → 对复核过的 code 运行 `confirm <code>...` 写入 `.freshfish/confirmations/` → `refs`（含 `unowned`/`unbound` 文档检测，新文档由 agent 决定归属与绑定后重建索引）→ `verify` → `trigger delivery.verify`。
- 命令速查：`go run ./cmd/freshfish help` / `help <command>`。