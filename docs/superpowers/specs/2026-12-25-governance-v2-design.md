# Freshfish 治理模型 v2 设计

## 意图

复杂项目接入 Freshfish 时，当前模型有四处结构性缺口：

1. 归属只有「路径前缀 + 一个 module 只能拥有一个 code」，无法表达多代码单元、通配范围与跨模块影响面。
2. `confirm` 是全局快照（单个 `docs.lock.json`），粒度粗、无审计信息、多分支必冲突，容易被随手全量确认。
3. 门禁覆盖有空洞：未绑定 docs/tests 的 code 静默放行；doc/test 变更与确认摘要不一致；测试文件变更不触发 tests 复核；pre-push 的 `docs HEAD` 在已提交的干净 HEAD 上变更为空；`refs` 无忽略规则、硬编码 `app/docs` 站点根、会扫到代码块里的链接。
4. 执行与建模能力不足：`trigger` 只允许 `go`/`true`/`false` 且无超时/目录；字段上限偏小、手写节点数量膨胀。

本设计一次性调整图模型、确认语义、引用门禁与执行配置，让 Freshfish 能被高复杂度仓库可信地接入。

## 目标

- **归属可扩展**：module 1:N 拥有 code；code 是纯归属单元；路径支持 glob 与 ignore；code 可声明 `dependsOn`，变更沿反向依赖传播到下游 code 的 docs/tests 复核。
- **确认局部化**：每个 code 一份确认记录，`confirm` 必须点名 code；取消全局快照文件与无参全量确认。
- **门禁与摘要一致**：code 归属文件、绑定文档、绑定测试以及依赖闭包内 code 的归属文件变化，都会使该 code 的确认失效，并在对应门禁中显示原因；测试变更触发 tests 复核；`docs`/`tests` 支持 `--auto` 基线，修复 pre-push/CI 上的空转。
- **接入噪声可控**：`refs` 支持仓库级忽略名单、可配文档站根、跳过 Markdown 围栏代码块与行内代码。
- **执行可接入主流工具链**：去掉仓库内固定 allowlist，改为仓库外（用户配置或环境变量）授权；仍不经 shell；code 支持 `dir` 与 `timeout`。
- **模型容量适配大仓**：放宽节点字段上限与条目上限。

约束保持不变：零第三方 Go 依赖、单二进制；hook 触发 → CLI 检测 → Agent 处理策略；退出码 `0/1/2`；stdout 只留 JSON（帮助除外）；纯图命令不扫描源码、不调 Git、不启子进程；Git 调用唯一走 `gitContext`；图读取限定 `.freshfish/`；确认记录原子写入。

## 非目标与反目标

- 不做源码/AST/语义分析，不判断文档或测试质量，不自动修改文件。
- 不引入 shell、并行步骤、矩阵、环境变量注入或 secrets。
- 不做 CODEOWNERS 同步、PR 内联评论、签名或远端审计；确认者身份由提交记录体现。
- 不支持旧 schema、旧 `docs.lock.json` 或旧命令兼容；本仓直接迁移。
- 反目标：再次出现全局确认快照；仓库内配置能自行扩大 trigger allowlist；误报导致 Agent 无条件 `confirm`。

## 方案与取舍

- **A 原地增强**：保留四层 1:1 链，只加 glob/ignore、依赖边、局部确认、配置与上限。改动小但 module↔code 绑定、执行链与归属链耦合保留，节点膨胀和建模成本问题仍在。
- **B 拆开归属图与执行图（选用）**：module 1:N code；workflow step 显式选要执行的 code；局部确认；依赖传播；配置化 refs 与 allowlist。一次解决四处根因，代价是 schema/CLI/节点/测试迁移一轮。
- **C 做薄接生态**：归属复用 CODEOWNERS、检查复用 CI。接入最省但形成两个事实来源，违背 SSOT 定位。

按 **1+2 → 3 → 4** 的切片实施，但共享同一份 schema 与记录格式，只做一次迁移。

## 图模型

节点类型不变：`workflow` / `business` / `module` / `code` / `doc`。知识字段与归属不变：workflow `trigger/gate`、business `goal/accept`、module `duty/boundary`、code `entry/verify`、doc `owner/review`。

### 关系变化

- `business.refs`：仍为恰好一个 module。
- `module.refs`：1–128 个 code ID。每个 code 必须被恰好一个 module 拥有（无主或重复拥有在 `Build` 报错）。
- `code.refs` / `module.paths` 等仍禁止跨层字段。
- `doc.refs`：code ID 列表（≤128），路径归属规则不变。

### workflow step

`steps.<id>` 从 `{business, pass, fail}` 变为 `{business, code, pass, fail}`：

- `business` 必须是 business；该 business 的唯一 module 必须通过 `refs` 拥有 `code`；
- `code` 必须声明非空 `command`；
- `trigger` 执行该 code 的 `command`，其余 pass/fail 语义不变。

### code 节点

必填：`summary`、`entry`、`verify`、`paths`（1–128 项）、`docs`、`tests`（两个键必须出现，可为空数组，≤128 项）——省略键视为声明不完整，在节点校验报错；空数组合法，表示作者显式决定该 code 不绑定文档/测试。

可选：

- `dependsOn`：code ID 数组（≤128），不能是自身，引用必须存在；语义为「本 code 依赖这些 code」。
- `command`：argv 数组（≤128），`argv[0]` 必须是不含路径分隔符的裸可执行名；被 workflow step 引用的 code 必须声明。
- `dir`：命令工作目录，相对仓库根，必须是合法仓库路径（`RepoPath`）；缺省为仓库根。
- `timeout`：Go duration 字符串（如 `"2m"`），必须大于 0；缺省不设超时。
- `tools`：保持提示性质（≤64 项，每项 ≤256 字节）。

### 上限调整

| 项 | 旧 | 新 |
|---|---|---|
| 数组条目（refs/steps/paths/docs/tests/dependsOn/command） | 32 | 128 |
| tools | 32 | 64 |
| summary | 512B | 2048B |
| 知识字段（trigger/gate/goal/accept/duty/boundary/entry/verify/owner/review） | 512B | 4096B |
| body | 4096B | 16384B |
| 单节点文件 | 16384B | 65536B |

## 仓库配置 `.freshfish/config.json`

新增仓库级配置，严格解码（拒绝未知字段），文件可选，上限 65536B；缺失视为空配置。

```json
{
  "ignore": ["vendor/**", "dist/**", ".github/**"],
  "docsSiteRoot": "app/docs",
  "baseRef": "origin/release"
}
```

- `ignore`（≤128 项）：glob 列表，只影响 `refs` 的文件全集（`unowned`、`unbound`、Markdown 链接扫描）；不影响归属匹配、门禁或摘要计算。
- `docsSiteRoot`：`refs` 解析站点根链接 `/foo` 的前缀，必须是合法仓库相对路径；缺省时站点根链接视为非本仓链接跳过。本仓设为 `"app/docs"`。
- `baseRef`：`docs --auto` / `tests --auto` 的最终回退基线，必须是可解析的 git 引用字符串（非空）。
- 该文件不得包含 allowlist 等执行授权配置。

## 路径匹配

code 的 `paths` 与配置的 `ignore` 共用一套语法：

- 无通配符且以 `/` 结尾：目录前缀，匹配该目录下所有文件；
- 无通配符且不以 `/` 结尾：精确文件路径；
- 通配符：`*` 匹配任意非 `/` 字符序列，`?` 匹配单个非 `/` 字符，`**` 匹配任意字符序列（可跨 `/`）；整条路径锚定匹配。需要覆盖目录时写 `dir/**`。
- 多个 code 同时匹配同一路径时的归属优先级：
  1. 精确文件路径；
  2. 目录前缀，最长者优先；
  3. glob：字面字符数多者优先；仍相同则 pattern 更长者优先；再相同按 pattern 字典序取先者。
- 不同 code 声明完全相同的 pattern 在 `Build` 报错。其他重叠合法，由优先级决定所有者，作者应写更具体的 pattern，不依赖兜底。
- `.freshfish/paths.json` 仍是派生索引：`pattern → {code, module, business}`；glob 在读取索引后编译匹配，字面路径仍走原有精确/前缀快路径。`index`/`check` 规则不变。

## 变更分类、依赖传播与复核范围

变更集来源不变：`<base>`（`git merge-base <base> HEAD` + 未跟踪文件）或 `--staged`。

文件分类优先级（对每个变更文件）：

1. 在某个 code 的 `docs` 绑定中 → 记入该 code 的 `changedDocs`；
2. 在某个 code 的 `tests` 绑定中 → 记入该 code 的 `changedTests`；
3. 能被 `Index.Locate` 归属 → 记入该 code 的 `changedFiles`（直接源码变更）。

被多个 code 同时绑定的文档/测试分别计入每个 code。删除 Go 专用的 `*_test.go` 特判，全部按显式绑定分类。

### 依赖传播

- 边：若 B `dependsOn` 包含 A，则 A 的变更影响 B；沿反向边计算传递闭包，环路用 visited 终止。
- 种子：有 `changedFiles` 的 code（direct source change）。仅 `changedDocs` / `changedTests` 不传播。
- 对每个受影响 code，记录 `impactedBy`：能到达它的种子 code 列表（排序、去重）。环路下种子自身不因传播重复列入 `impactedBy`。

### 复核条目

- docs 门禁条目：`docs` 非空，且 `changedFiles`、`changedDocs`、`impactedBy` 任一非空。
- tests 门禁条目：`tests` 非空，且 `changedFiles`、`changedTests`、`impactedBy` 任一非空。
- 条目按 code ID 排序。`docs`/`tests` 报告字段：
  - docs review：`code`、`changedFiles`、`changedDocs`、`impactedBy`（omitempty）、`docs`、`docNodes`、`module`、`confirmed`；
  - tests review：`code`、`changedFiles`、`changedTests`、`impactedBy`（omitempty）、`tests`、`module`、`confirmed`；
  - 顶层仍为 `{base, changed, reviews}`。

### `--auto` 基线

`docs` 与 `tests` 的第一个参数接受 `<base> | --staged | --auto`。`--auto` 解析顺序：

1. 环境变量 `FRESHFISH_BASE`（CI 在 push/tag 时设置，CI PR 仍直接用 `BASE_SHA`）；
2. 当前分支上游 `@{upstream}`（`git rev-parse --abbrev-ref --symbolic-full-name @{upstream}` 可解析时）；
3. 配置 `baseRef`；
4. 都不存在则退出 2。

`trigger` 不新增参数；子进程继承环境，因此 workflow 中 `docs --auto` / `tests --auto` 在本地 hook 与 CI 都能工作。本仓 `workflow.delivery` 的 docs/tests 步改用 `--auto`。

## 确认记录与命令

### 记录文件

- 路径：`.freshfish/confirmations/<code>.json`，每个 code 一个文件；删除 `.freshfish/docs.lock.json`。
- 严格 schema：

```json
{
  "version": 1,
  "commit": "<git HEAD sha>",
  "confirmedAt": "2026-12-25T08:00:00Z",
  "digest": "sha256:<hex>"
}
```

- `version` 必须为 1；`digest` 形如 `sha256:<64 hex>`；`commit` 与 `confirmedAt` 仅作记录，不参与判定。身份由提交该文件的 git 提交记录体现。

### 摘要算法

对 code B，取以下文件集合去重排序：

- B 及其 `dependsOn` 传递闭包（即 B 依赖的全部 code）的归属文件（能被 `Index.Locate` 归到这些 code 的文件）；
- B 的 `docs` 与 `tests` 绑定路径。

逐个文件按 `path\0长度\0内容\0` 喂入 sha256；不存在于工作树的文件跳过。结果 `sha256:<hex>`。

含义：依赖闭包内任意 code 的归属文件变化、或 B 自己的绑定文档/测试变化，都会使 B 的摘要变化，与上面的复核范围一致。

### 命令

- `freshfish confirm <code>...`（至少一个参数）：校验每个参数都是存在的 code 节点；逐个计算摘要并原子写入 `.freshfish/confirmations/<code>.json`（目录不存在则创建）；stdout 输出 `{"confirmed":[按字典序]}`。无参调用是用法错误（退出 2）。不要求 code 有 docs/tests 绑定。
- `freshfish verify`（替代 `lock`）：对每个 `docs` 或 `tests` 非空的 code 检查记录存在且摘要一致；输出 `{"checked":N,"issues":[{"code","reason"}]}`，`reason` 为 `missing confirmation` 或 `digest changed`；有问题退出 1，stderr 提示 `run freshfish confirm <code>`。不再有全局 `lock` 命令。
- `docs` / `tests` 的 `confirmed`：按上述摘要算法与对应记录比较；记录缺失或不一致均为 `false`。
- 门禁只读记录，从不自动写入或自动确认。

### 迁移

本仓删除 `.freshfish/docs.lock.json`，为每个 `docs` 或 `tests` 非空的 code 生成确认记录并提交。

## refs 门禁调整

- 文件全集先过滤配置 `ignore` 命中的路径，再做 `unowned`、`unbound` 与 Markdown 扫描；声明路径存在性校验不受 `ignore` 影响。
- Markdown 链接扫描跳过围栏代码块（` ``` ` 与 `~~~`，按行首可选空白开始，遇到同类围栏结束）与行内代码（反引号串包裹的片段）；链接提取仍用现有正则，不校验锚点、不支持引用式链接。
- 站点根链接（以 `/` 开头）仅在配置了 `docsSiteRoot` 时解析为 `<docsSiteRoot>/...`（无扩展名补 `.md`）；未配置则视为非本仓链接跳过。
- `unowned` / `unbound` 判定与退出码不变。

## trigger 执行与 allowlist

### allowlist 来源（仓库外）

生效 allowlist = 内置集合 `{go, true, false}` ∪ 用户配置文件 ∪ 环境变量：

- 用户配置文件：`os.UserConfigDir()/freshfish/config.json`，严格解码，可选字段 `"allow": ["npm", "node", ...]`；文件缺失视为空。
- 环境变量 `FRESHFISH_ALLOW`：逗号分隔的可执行名列表，去空白、忽略空项。
- 每项必须是不含 `/`、`\`、`.`、`..` 的裸名称；匹配 `argv[0]` 精确相等。
- 仓库内文件（含 `.freshfish/config.json` 与节点定义）不能扩大 allowlist；未授权命令在 `trigger` 执行前报错，退出 2。

### 执行

- `trigger` 每步取 workflow step 的 `code.command`，校验 `dir`、`timeout` 与 allowlist 后 `exec.CommandContext` 直接执行，不经 shell；stdout/stderr 汇入 stderr。
- `dir` 作为 `cmd.Dir`；`timeout` 创建单步 deadline：超时杀进程并按该步失败（沿 `fail` 边）处理，stderr 注明 `step <id>: timeout`。非零退出仍为步骤失败；进程被外部信号取消仍为退出 2。
- 命令无法启动（如可执行文件不存在）为执行错误，退出 2。

## 兼容与迁移范围

无兼容层。本仓直接迁移：

- `.freshfish/nodes/module.*.json`：`refs` 继续指向 1 个 code；schema 校验放宽为 1–128，现有文件天然合法。
- `.freshfish/nodes/workflow.delivery.json`：每个 step 增加 `code` 字段；`lock` 步改名 `verify`；docs/tests 步命令改用 `--auto`。
- `.freshfish/nodes/code.*.json`：为缺 `tests` 键的 `code.docs-site` 显式补 `"tests": []`；docs-site 的 docs/tests 与命令保持可用。
- 新增 `.freshfish/config.json`：`docsSiteRoot: "app/docs"`，按需写 `baseRef`、`ignore`。
- 删除 `.freshfish/docs.lock.json`，生成 `.freshfish/confirmations/*.json`。
- 更新 `cmd/freshfish`、`internal/graph`、`help.go`、测试、`README*.md`、`ARCHITECTURE.md`、`AGENTS.md`、`skills/freshfish/SKILL.md`、`app/docs/guide/*`、CI 与 lefthook（CI push 设置 `FRESHFISH_BASE`；本仓 hook 的 trigger 走 `--auto`）。
- 本设计文档绑定到 `code.docs` 的 `docs`。

## 验收

- 所有现有与新增测试通过：`go test -count=1 ./...`、`npm test`。
- 新行为用真实临时仓库测试（`t.Chdir`，不 mock 文件系统）覆盖：
  - glob 匹配与优先级、字面目录、重复 pattern 报错、ignore；
  - module 1:N code、step 指定 code 校验、code 无 command 被引用报错；
  - `dependsOn` 传递/环路/`impactedBy`、摘要随依赖闭包失效；
  - `docs`/`tests` 的 `changedDocs`/`changedTests`/`impactedBy`、测试变更触发 tests 复核；
  - `confirm <code>...` 局部写入与原子性、无参报错、`verify` 缺失/摘要变化；
  - `--auto` 基线（`FRESHFISH_BASE`、上游、`baseRef`）；
  - `refs` 忽略、站点根有/无、围栏与行内代码跳过；
  - allowlist 默认/用户配置/环境变量、仓库配置不能扩权、`dir`、`timeout`；
  - 字段上限与必填 `docs`/`tests` 键校验。
- `go run ./cmd/freshfish check`、`refs`、`trigger delivery.verify` 全部通过。

## 留给实现者

函数划分、JSON 解码中「键必须存在」的具体实现方式、glob 编译与匹配缓存结构、错误文案与测试文件拆分由实现者决定；涉及本仓治理节点与文档的同步按 AGENTS.md 流程执行。