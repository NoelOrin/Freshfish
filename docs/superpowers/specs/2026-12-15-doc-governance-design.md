# 文档治理：代码变更触发文档更新门禁

日期：2026-12-15

## 意图与为什么

文档会腐化：写着写着就和代码对不上了；改完代码后也没有任何硬约束逼着人或 Agent 同步文档，所以腐化没人拦得住。AgentGuard 已经有硬约束骨架（`trigger` 执行编排声明的命令、按退出码判定通过或阻断），但治理图只认代码文件，文档既没有归属，也没有和代码建立绑定，门禁管不到文档。

## 目标

- 治理图成为「代码 ↔ 文档」绑定的唯一来源（SSOT）。
- 交付门禁在代码变更而绑定文档未变更时阻断，复用现有 `trigger` 语义。
- 能力对下游仓库通用；本仓库先接入验证。

## 非目标

- 判断文档内容是否真的写对了：只判定绑定文档文件是否进入变更集。
- 文档责任人/知识字段（那是一等 doc 节点方案，未来可升）。
- 自动生成文档、自动安装 git hook。

## 反目标

- 在治理图之外另建绑定配置（第二来源会再次腐化）。
- CLI 读源码正文或做 AST 分析。

## 约束

- `Store.FS` 只覆盖 `.agentguard/`，`check` 无法 stat 仓库里的文档文件，不做存在性检查。
- `trigger` 执行命令不经 shell；`command` 是 argv 数组。
- 退出码语义保持：0 成功、1 阻断或未命中、2 用法/配置/执行错误。
- `paths.json` 与 `*.mmd` 是派生物，不手改。

## 方案（Approaches）

**A（选中）：绑定挂在 code 节点上。** 给 code 节点加 `docs` 字段列出文档路径；新增 `agentguard docs <base>` 门禁子命令，用 `git diff --name-only <base>` 取变更集，命中被绑定代码而绑定文档未改则阻断。改动集中在节点模型、CLI、本仓库接入三处，沿用四层结构，SSOT 不破坏。

**B：文档作为一等节点（doc 层）。** 新增 `doc` 节点类型与自己的知识字段，`paths` 指向文档、`refs` 指回 code 节点，module 的 `refs` 扩为 code + docs。能回答「谁负责这份文档」，治理更完整；代价是四层结构、校验、索引、CLI 全改，还要决定文档是否单独占业务编排分支。对当前痛点属于过度设计。

**C：只加外部门禁脚本，不放进图。** 绑定关系留在脚本里，成为第二来源，容易再次腐化；与「CLI 通用能力」的方向冲突，淘汰。

选 A 的理由：code 节点已有 `paths`（代码归属），由它承载「这段代码对应哪些文档」最自然；不需要新派生物、不需要改四层结构，改动面最小。B 留作未来需要文档责任人字段时再升。

## 设计

### 1. 节点模型

`Node` 增加 `Docs` 字段，类型为 `[]string`，JSON 键为 `docs`（`omitempty`）。

- 仅 `code` 节点可声明；其他层声明即 `validate` 拒绝，与现有 `tools` 规则一致。
- 数量不超过 `maxItems`（32）；每项必须是合法 `RepoPath`、非空、节点内不重复。
- 语义：本 code 节点覆盖的代码发生变化时，其 `docs` 至少有一个文件同时进入变更集；文档路径按精确路径匹配，不做目录通配。
- 不要求文档路径存在：`Store` 看不到仓库文件，存在性由 git 变更集隐含。
- `paths.json` schema 不变，`check` 只复用 `Build` 对全部节点的校验，不新增派生文件。

### 2. 图查询

`internal/graph/docs.go` 新增 `Store.DocBindings() (map[string][]string, error)`：读取节点，返回 `codeID → []docPath`。只做图内查询，不读源码、不调 git。

### 3. `agentguard docs <base>` 子命令

- arity 为 2；`base` 是非空 git 参照（`HEAD`、`origin/main` 等），且不能以 `-` 开头，避免被 git 当成选项。
- 在仓库根用 `exec.CommandContext` 执行 `git -c core.quotePath=false diff --name-only -z <base>` 与 `git ls-files --others --exclude-standard -z`，不经 shell，沿用现有 signal context。前者取相对 base 的变更（含已暂存），后者补未跟踪的新文件；`-z` 按 NUL 拆分，避免空格与非 ASCII 路径被 git 引号包裹后匹配失败。
- 读取 `paths.json`（新鲜度由 `check` 保证，`docs` 不重复校验）；两组 git 输出按 NUL 拆分、过滤空项，合并为变更集。
- 对每个变更路径用 `Index.Locate` 找到 code 节点；该节点若有 `docs` 绑定，而绑定文档中没有任何一个在变更集里，记为一条违规。
- stdout 输出稳定 JSON：`{"base":"...","changed":N,"violations":[{"code":"...","docs":["..."]}]}`；stderr 输出可读违规行。
- 退出码：0 无违规；1 有违规；2 用法错误、索引读取失败或 git 执行失败。
- 边界：先收集全部 `docs` 声明形成文档路径集合；变更集中命中该集合的路径直接跳过，文档单独改动不触发门禁，避免被文档的文件归属误判为代码变更。

### 4. 本仓库接入（dogfood）

- 新增 `internal/graph/docs.go`（`DocBindings` 实现），由新 code 节点 `code.docs` 拥有；`cmd/agentguard/main.go` 增加 `docs` case，仍由 `code.cli` 拥有。
- 新增三个节点：`code.docs`（paths 为 `internal/graph/docs.go`，command 为 `go run ./cmd/agentguard docs HEAD`，必填 `entry`/`verify`）、`module.docs`（refs → code.docs）、`business.docs-sync`（refs → module.docs）。
- `workflow.delivery` 增加一步 `docs`，接在 `validate` 之后、`test` 之前：`validate → docs → test → passed`，任一步 fail → blocked。门禁定位为交付前校验，本仓库 `command` 用 `HEAD` 检查未提交变更；CI 需在自己的治理图里把 base 换成目标分支，例如 `origin/main`。
- 给 `code.graph` 与 `code.cli` 节点加 `docs`：README.md、AGENTS.md、skills/agentguard/SKILL.md（按各自覆盖范围分配）。
- 重新生成 `paths.json` 与 `delivery.verify.mmd`（派生物，不手改）。

### 5. 测试

- `internal/graph/graph_test.go`：docs 字段校验（仅 code、上限、非法路径、重复）、`DocBindings` 映射。
- `cmd/agentguard/main_test.go`：`docs` 用法错误(2)、临时 git 仓库中 0/1 退出码与违规报告；编排新增步骤后的 trigger 行为与快照测试。
- 真实仓库跑 `go run ./cmd/agentguard trigger delivery.verify`，失败即修，不绕过。

### 6. 文档与技能

- README.md：补 `docs` 字段说明与 `agentguard docs <base>` 命令、门禁语义。
- skills/agentguard/SKILL.md：命令表、固定顺序、维护说明同步。
- AGENTS.md：若门禁说明需要同步则更新。

### 7. Reviewer 提问的结论（我的决定，非用户确认）

- CI/干净检出：`docs` 定位为交付前门禁，base 是参数；本仓库用 `HEAD` 检查未提交变更，CI 自行在编排 `command` 里换目标分支。不为 CI 另建机制。
- 未跟踪文件：纳入变更集，用 `git ls-files --others --exclude-standard -z` 补齐，避免新增代码文件绕过门禁。
- docs 路径语义：文档文件用精确路径匹配；不支持目录通配，想覆盖一个目录下的文档就逐个列出。
- 文档自身变更：命中任意 `docs` 声明的变更路径直接跳过，文档单独改动不触发门禁，避免误报。
- 空格与非 ASCII 路径：用 `-z` NUL 分隔读取，避免 git 引号转义导致匹配失败。
- git 超时策略：复用现有 signal context，不额外设时限。
- 违规 JSON 字段名、本仓库各 code 节点具体认领哪些文档路径：交给实现者决定。
