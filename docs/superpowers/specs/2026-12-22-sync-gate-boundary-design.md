# 同步门禁收敛与 Git 单一边界

日期：2026-12-22

## 意图与为什么

这轮优化要同时降低维护成本、修正行为漂移，并给出门禁是否值得保留的证据。用户已选择“全部优化”，具体取舍由我决定。

- `cmd/agentguard/docs.go` 和 `cmd/agentguard/tests.go` 各有一份结构相同的同步门禁：校验 base、选择变更集、过滤绑定路径、按归属归并、输出报告。两套控制流已经产生漂移：tests 还会跳过 `_test.go`，docs 只跳过被绑定的测试文件。工作树里两个新增的未跟踪测试文件就让 `docs HEAD` 把测试当成 `code.cli` 的源码变更并报违规，而 `tests HEAD` 通过。
- Git 调用分散在 `gitdiff.go`、`refs.go`、`lock.go`、`stale.go`：没有统一的仓库解析、工作区固定和仓库配置隔离；非 git 目录直接透出 git 的 `fatal:`；`refs` 和 `confirm` 在一次命令内重复解析仓库。
- 仓库里还留着两个未跟踪的先行测试 `cmd/agentguard/gitcontext_test.go`、`nongit_test.go`，它们调用尚不存在的 `resolveGit`、`parseRepoSlug`，使 `cmd/agentguard` 测试包当前无法编译。这两个文件是本次工作的输入，必须保留并纳入回归。
- 现有门禁的成本与命中情况没有可复核的证据。本轮用已有评测与仓库历史补上这一块，但不为此新增运行时遥测，也不预设要删除任何门禁。

## 目标

- 文档与测试同步门禁只有一份判定实现，两个子命令只保留入口、绑定来源与输出字段的差异。
- 两个门禁对“是否源码变更”的语义一致：所有被绑定的 docs/tests 文件以及 `_test.go` 文件都不算源码变更；未被绑定的 `_test.go` 同样不触发 docs 违规。
- 所有 git 调用集中到一个内部 `gitContext`：一次解析仓库根与 git 目录，之后固定 `--git-dir` / `--work-tree`，禁用仓库配置的 hooks 与 fsmonitor，错误信息可读且不泄漏原始 `fatal:`；纯图命令仍然不依赖 git。
- CLI 命令、参数、JSON 字段名和退出码含义保持不变；修复两处已知不一致：docs 对未绑定测试文件的误报，以及 `--staged` 没有排除生成物 `.agentguard/docs.lock.json`。
- 现有先行测试转为通过的回归测试；新增判定与 Git 边界测试。
- 交付前 `go run ./cmd/agentguard trigger delivery.verify` 全绿；治理图、索引与派生快照同步更新。
- 用同一台机器的前后基准与一次性的提交历史审计，记录门禁耗时、git 子进程数与命中情况。

## 非目标

- 不改节点 schema、不改 CLI 命令表与 JSON 报告字段、不改变 0/1/2 退出码语义。
- 不改 lock 的摘要算法与锁文件格式，不改 stale 的时间比较算法。
- 不新增门禁类型、插件式规则系统、配置项、遥测、常驻报告命令或 hook 管理。
- 不删除或放宽现有门禁；审计结论只用于判断后续方向。
- 不改 CI 工作流、npm 包装器、发布流程或分支管理。

## 反目标

- 保留两套循环、仅用一组测试表对齐——实现仍然分叉。
- Git 边界失败时退回当前目录、无固定仓库上下文的 git 调用。
- 为了“可扩展”抽出用不到的泛型规则框架。
- 借性能或统一之名悄悄改变判定语义；任何行为变化都必须在本文与文档里写清。

## 约束

- Go 1.24，只用标准库，不引入依赖。
- 所有命令在仓库根目录运行；`.agentguard/` 是归属与绑定唯一来源。
- 工作树中的 `gitcontext_test.go`、`nongit_test.go` 是用户已有工作，不丢弃、不改写其断言（除非实现后发现断言与本文冲突，应先回到设计）。
- 按分支规范在 `feature/sync-gate-boundary` 完成；不直接改 `release`。
- 交付前同步受影响的治理节点、文档、索引与快照，运行 `agentguard confirm` 后跑交付门禁；开发中只跑相关包的定向测试。

## 方案（Approaches）

### 同步门禁

**A（选中）：`cmd/agentguard/sync.go` 承载共享判定。** docs 与 tests 各保留一个门禁描述（取哪张绑定表、违规 JSON 用哪个字段）和各自的报告类型，改 base 校验、变更集过滤、归属归并、排序、输出与退出码只有一份。图包只继续提供绑定查询，不承担门禁语义。代价是 CLI 包多一个内部文件，需要克制别把它做成插件框架。

**B：把判定放进 `internal/graph`。** 可以让 CLI 更薄，但图包会开始承担“门禁的业务判定”，JSON 报告仍留在 CLI，职责被切开；与现有模块边界不符。淘汰。

**C：保留两份实现，只共享测试表。** 能提前发现下一次漂移，但漂移的根源还在。淘汰。

### Git 访问

**A（选中）：显式的 `gitContext` 网关。** `resolveGit` 得到仓库根与 git 目录；所有查询方法都通过同一个受控执行函数带固定目录与安全配置；`cachedGit` 以当前目录为键在同一进程内复用解析。`cmd/agentguard/gitcontext.go` 取代 `gitdiff.go`，成为唯一启动 git 的文件；`stale.go` 只留时效判断，不再直接读历史。代价是非仓库检查多一次 `rev-parse`，需用基准如实记录。

**B：只共享一个 `runGit` 小函数。** 能统一错误文案，但不固定仓库边界，也不隔离仓库配置，仍未回答“是否会发生意外执行”。淘汰。

**C：改用 go-git 库。** 引入依赖并重写变更集、历史语义，行为差异大，远超需求。淘汰。

### 门禁价值

**A（选中）：用现有评测与一次性历史审计取证。** 隔离 worktree 中对相同提交状态跑改动前后的 `eval` 基线，外加一次性的 git 历史与当前门禁输出审计；结论随交付说明给出，不增加长期运行面。

**B：内置遥测/使用计数器。** 需要存储、隐私与额外契约，还要长期维护；本期不需要。淘汰。

**C：先删改有疑问的门禁再优化。** 没有证据就改变产品规则。淘汰。

## 设计

### 1. 一份同步判定

输入：去重后的非空变更路径集合 C、`graph.Index`、docs 与 tests 两张绑定表、当前门禁要检查的字段 F（docs 或 tests）。

1. **非源码集合**：docs 绑定与 tests 绑定里的全部文件路径，加上任何以 `_test.go` 结尾的路径。两个门禁共用同一个判断。被绑定为文档或测试的文件不再因为恰好落在某个 code 节点的 `paths` 下而被当成源码。
2. 对 C 中每个不在非源码集合的路径，用 `Index.Locate` 找 code 节点；未命中或该节点没有 F 绑定则跳过。
3. 若该节点的 F 绑定非空，且其中没有一个文件出现在 C 中，记一条违规（code 与 F 的绑定列表）；同一节点只记一次。
4. 违规按 code 升序。报告仍为 `{base, changed, violations}`：`changed` 是 C 的元素个数；docs 违规字段为 `docs`，tests 为 `tests`，空违规是 `[]`，不输出 `null`。
5. 退出码：无违规 0；有违规 1（stdout JSON，stderr 每个违规一行，措辞沿用现状）；用法、图/索引读取、Git 执行错误等为 2。

base 检查（空或 `-` 开头，`--staged` 除外）与“`--staged` 用 index 变更，否则用 merge-base 变更”的入口差异也收敛到共享入口；两者最终调用同一判定函数。测试仍可注入 `changedFunc` 而不启动 git。

**明确的行为变化**：

- docs 门禁不再因未绑定的 `_test.go` 报违规（当前工作树的两个新测试文件就是实例）。tests 门禁行为不变。
- `--staged` 与 merge-base 变更集都排除 `.agentguard/docs.lock.json`（当前只有后者排除）。生成物不计入 `changed`，单独 `confirm` 加暂存不会凭空产生 docs/tests 违规。

其余当前已覆盖的用例（代码改而文档/测试未改、同变更集同步、仅文档、仅测试、仅未绑定测试、空格路径、无主路径）保持原判定。

### 2. 结构与治理归属

- `cmd/agentguard/sync.go`：唯一的同步判定与公共报告路径。`docs.go`、`tests.go` 只保留各自门禁描述与输出类型，不再各自写循环。新增 `cmd/agentguard/sync_test.go` 覆盖共享规则。
- 治理图里删掉 `module.docs-tests` 与 `code.docs-tests`；`business.docs-tests` 改指 `module.docs`，让 `module.docs` / `code.docs` 成为两个同步门禁共同的所有者。`code.docs` 的 paths 纳入 `sync.go`、`tests.go`，tests 纳入两份门禁测试与新的共享测试，entry/verify/summary 同步改写。`module.docs` 的 duty/boundary/summary 改成“同步门禁共享引擎 + 文档/测试两个入口”，不再声称不实现违规判定。
- `cmd/agentguard/gitcontext.go` 归属 `code.git-workflow`；删除 `gitdiff.go` 后该 code 节点的 paths 指向新文件。`code.docs-stale` 不再拥有任何 git 调用。`module.git-workflow` 的 duty/boundary/summary 改写为“全部 Git 访问的唯一网关与变更集查询”。
- `code.docs`、`code.git-workflow` 的 docs/tests 绑定按实际改动的文件补齐；文档、授权不变的其它节点不动。新设计文档加入 `code.docs` 的 docs 绑定。
- 重新生成 `.agentguard/paths.json`；编排未变也照常重生成 `delivery.verify.mmd` 校验。`confirm` 只通过命令写入锁文件，不手改。

### 3. Git 单一边界

`cmd/agentguard/gitcontext.go`：

- `type gitContext struct { root, gitDir string }`；`root` 是工作树根，`gitDir` 是绝对 git 目录。
- `resolveGit(ctx) (gitContext, error)`：在当前目录跑 `git rev-parse --show-toplevel --absolute-git-dir`，得到两行绝对路径。失败时返回包装后的可读错误。
- `cachedGit(ctx)`：以当前工作目录为键在进程内缓存解析结果（含错误），带互斥保护；cwd 变了必须重新解析（测试会用 `t.Chdir` 在不同临时仓库之间切换）。
- 所有 git 进程都走一个私有执行函数：`exec.CommandContext` 保留取消传播；`cmd.Dir = root`；参数固定带 `--git-dir <gitDir> --work-tree <root>`；配置固定 `-c core.hooksPath=<os.DevNull>`、`-c core.fsmonitor=false`、`-c core.quotePath=false`；环境设 `GIT_OPTIONAL_LOCKS=0`。解析命令本身也在执行前带安全 `-c` 项。目录与配置固定保证仓库外配置或钩子不能借门禁执行。
- 错误统一包装为 `git <子命令>: <去掉 fatal: 前缀的 stderr>`；缺失 git 可执行文件同样可读。CLI 打印后返回 2。
- `gitContext` 查询方法覆盖：merge-base 变更集、staged 变更集、ls-files 全集、HEAD、带时间戳的分组最后改动、origin 仓库 slug。旧的包级入口保留原有名字与可注入的测试缝，但内部只调用 `cachedGit` 与这些方法。
- merge-base 变更集用 `git diff --merge-base <base> --no-renames --name-only -z`（不再先单独执行 `merge-base`）再加 `ls-files --others --exclude-standard -z`。这样“解析 + 两次查询”总共三次 git 进程，和现在 docs/tests 的三次持平。过滤 `.agentguard/docs.lock.json` 放在这里，HEAD 与 staged 两条路共用。
- `staged`：`git diff --cached --no-renames --name-only -z`，同样过滤生成物。
- `gitLastChange` 从 `stale.go` 移到 Git 边界，输入输出不变，仍是单次 `git log --format=__CT__%ct --name-only -- <paths...>`；`stale.go` 只保留分组、比较、报告。
- `gitRepoSlug` 改为 `git remote get-url origin` + 纯函数 `parseRepoSlug(raw)`：接受 `https://github.com/...`、`ssh://git@github.com[:port]/...`、`git@github.com:...`（含 `.git` 后缀），返回 `owner/repo`；非 github.com 主机或不可解析返回空串。现有先行测试列出的用例全部满足。取不到 origin 仍返回空串（保持 refs 现状）。
- 非 git 目录：全部需要仓库状态的门禁（docs、tests、docs/tests `--staged`、refs、stale、lock、confirm）退出 2，stderr 含可读的 git 错误且不含 `fatal:`；events/show/locate/locate-many/index/check/graph 不触发任何 git 调用。

### 4. 需要新增或充实的测试

- 同步门禁共享用例：同一份输入分别跑 docs 与 tests，验证“判定是否要同步”的分类一致；新增“未绑定 `_test.go` 不触发 docs 违规”与“staged 也排除 lock 文件”的用例。保留并继续跑原有 docs/tests 用例，验证 JSON 字段名和退出码没有回归。
- Git 边界：接纳现有 `gitcontext_test.go`、`nongit_test.go`；补充 merge-base 与 staged 两种路径都排除锁文件、仓库配置指向恶意 fsmonitor 命令时不会执行（以标记文件不存在为证）、`resolveGit` 指向真实 root/gitDir、先行测试继续覆盖钩子不执行、子目录调用返回仓库根相对路径。
- 开发中定向跑 `go test ./cmd/agentguard ./internal/graph` 等相关包；结束前用 `trigger delivery.verify` 运行仓库声明的全量命令。另跑 `gofmt -l`、`git diff --check`。
- 评测与审计：沿用 `eval/bench-cli.sh` 的方式，在隔离 worktree 对相同提交状态测 before/after，报告 docs/tests/refs 等只读命令的延迟分位与 git 子进程数量；用 git 历史与当前门禁输出做一次门禁命中/成本审计。审计依赖当前规则回放历史，可能高估或低估，只作为方向性证据，不写成永久结论。结果随交付说明报告，不新增常驻产物。

### 5. 文档与交付

- README 的同步门禁段补充共享语义与未绑定 `_test.go` 规则；安全约定把 Git 访问边界写成实际行为（固定目录、配置隔离、错误包装、纯图命令不依赖 git）。
- `skills/agentguard/SKILL.md` 以及 `app/docs/docs/guide/` 中若有过时描述则同步；不改命令表与退出码表。
- 交付前按顺序生成索引、刷新/复核快照、`agentguard confirm`、`go run ./cmd/agentguard trigger delivery.verify`；任何阻断都修到通过，不绕过。
- 设计文档提交到特性分支；产品实现、测试与文档在获得批准后按计划继续。

## 留给实现者

- 共享门禁描述符与报告适配的具体类型/函数命名；共享测试放在现有测试文件还是新文件由实现者按内聚决定（但必须在 code.docs 的 tests 绑定中）。
- `gitContext` 内部私有方法与错误包装的精确措辞（只受上述可读性、去 `fatal:` 与退出码约束）。
- 基准采样次数、是否分多次运行取中位数，以及审计脚本放 `.tmp/` 的临时实现。
- 具体 commit 拆分与提交信息。

