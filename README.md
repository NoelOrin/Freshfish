# AgentGuard

AgentGuard 是一个独立 Go CLI（Go 1.24+）。它把仓库治理拆成四层：**业务编排 → 业务 → 模块 → 代码**。同一个编排定义既能触发执行，也能导出局部流图。不扫描源码或 AST。

## 项目定位

AgentGuard 是**仓库治理门控 CLI**：把「谁负责这个文件、这个模块干什么、代码改了提醒谁复核什么文档、交付前跑什么门禁」写进仓库内的 `.agentguard/` 治理图（唯一来源），由 CLI 按图定位归属、提醒复核、判定通过与阻断。

它**不是** agent、不代替阅读文档内容、不做腐化评分、不扫描源码或 AST、不安装或托管 Git hook，也不依赖外部服务。对文档的角色是**门控提醒**：对应代码变更时给出绑定文档、doc 节点 `owner`/`review` 与模块职责，要求 agent 复核后运行 `confirm` 才放行；不判断文档内容是否正确，也不要求绑定文档必须改动。对外可通过 `skills/agentguard` 链入任意 Agent 运行时。

## 文档站

文档站是独立包，位于 `app/docs`（VitePress），集中呈现快速开始、命令参考、四层治理模型、下游接入与文档复核门控；内容以索引化方式指向本仓库的真实文件，治理定义仍是唯一来源。依赖的 pnpm 版本由 `app/docs/package.json` 的 `packageManager` 指定（需要 Node.js 22+），CI 的 pnpm/action-setup 从该文件读取并用 Node 22。

```sh
cd app/docs
pnpm install
pnpm dev       # 本地预览
pnpm build     # 静态构建，产物在 docs/.vitepress/dist
```

推送 `v*` 标签时 CI 会重新构建并部署文档站，使文档与版本同步；也可手动触发。包说明见 [app/docs/README.md](app/docs/README.md)。

## 从路径或事件进入

从仓库根目录运行：

```sh
go run ./cmd/agentguard locate internal/graph/workflow.go
go run ./cmd/agentguard show module.graph
go run ./cmd/agentguard events
go run ./cmd/agentguard graph delivery.verify
go run ./cmd/agentguard docs HEAD
```

`locate` 只读路径索引：精确文件优先，其次是最深的目录前缀；新文件也能定位。返回代码、模块和引用该模块的业务 ID。`locate-many <path>...` 在一次进程里解析多个路径，返回以路径为键的对象，未命中的值为 `null`；agent/CI 批量定位时用它摊薄启动与解析成本。`show` 每次只读一个节点，按需用返回的引用继续下钻；`graph` 只导出指定事件对应的编排，不展开业务、模块或源码。未命中不会回退到全图扫描。

## 性能评测

`eval/` 提供只读的性能基准，不参与治理编排也不进入 npm 包：`./eval/bench-cli.sh` 采集各 CLI 子命令的耗时分位数，`./eval/bench-scale.sh` 用合成图测 `locate`/`index`/`check` 的规模伸缩。用法见 [eval/README.md](eval/README.md)。

## 文档复核门控

code 节点用 `docs` 声明该范围覆盖的文档路径。只要对应代码改了，就要求 agent 顺着对应信息检查这些文档要不要改：

```sh
go run ./cmd/agentguard docs HEAD
```

命令以 `git merge-base <base> HEAD` 为基准取变更集（并合并未跟踪的新文件），按 `locate` 的归属规则比对；`--staged` 只读已 `git add` 的 index 变更。stdout 是给 agent 消费的 JSON：`{"base":"HEAD","changed":3,"reviews":[{"code":"code.docs","changedFiles":["cmd/agentguard/docs.go"],"docs":["README.md"],"docNodes":[{"id":"doc.agentguard","owner":"...","review":"..."}],"module":{"id":"module.docs","duty":"...","boundary":"..."},"confirmed":false}]}`；stderr 每个未确认的 code 输出对应文档、doc 节点 `owner`/`review`、模块 `duty`/`boundary` 提醒。退出码 `1` 表示有代码变更尚未确认复核、`0` 表示已全部确认、`2` 表示用法或 git 错误；不计算腐化程度，也不要求绑定文档必须改动。CI 把 `HEAD` 换成目标分支（例如 `origin/release`）。

agent 收到提醒后，对每个 code 节点逐项核实 `docs` 绑定文档、`docNodes` 的 `owner`/`review` 与 `module` 的 `duty`/`boundary`，据此判断文档是否需要更新；需要就改，不需要就保留原样。复核完成后运行 `agentguard confirm`，写下的确认记录与当前状态摘要一致时门控才放行。行为约束见 [skills/agentguard/SKILL.md](skills/agentguard/SKILL.md) 与 AGENTS.md。

`docs` 与 `tests` 共用 `cmd/agentguard/sync.go` 的变更集与非源码分类：被绑定的文档、被绑定的测试以及任意 `_test.go` 都不算源码变更；生成物 `.agentguard/docs.lock.json` 在 merge-base 与 `--staged` 两条路径都从变更集排除。

## 测试同步门禁

`tests` 字段只属于 `code` 节点，列出该范围覆盖的测试文件。改代码时若绑定测试没有任何一个进入同一变更集，`agentguard tests <base>` 退出 1；只改测试或只改文档不误报。`refs` 会校验声明的测试文件存在，`lock` 的摘要覆盖 paths 内全部文件（含测试）。

## 文档引用门禁

`agentguard refs` 检查文档指向的对象真实存在：`docs` 声明的每个文件必须存在，Markdown 中指向本仓库的链接必须可解析，没有 code 归属的路径会列在 `unowned`。退出码 `0` 无问题、`1` 有缺失、断链或无主路径、`2` 用法或执行错误。

`delivery.verify` 的步骤是 `validate → docs → tests → refs → lock → test`。`docs` 步提醒复核并要求确认，`lock` 步校验同一份确认记录；GitHub pull_request 的 gate job 先用 PR base sha 调 `agentguard docs`，再跑 `trigger delivery.verify`。

## 文档确认记录

`agentguard confirm` 为每个有 docs 绑定的 code 节点写一条 `.agentguard/docs.lock.json` 记录：`commit` 是确认时的 HEAD，`digest` 按该节点的 paths 与 docs 文件内容算 sha256。`agentguard lock` 重新计算并比对，缺失或摘要变化退出 `1`，一致退出 `0`。

`confirm` 只在 agent 顺着复核清单完成判断后手动运行，不进入门禁。

## Git 协同

`docs <base>` / `tests <base>` 的变更集从 `git merge-base <base> HEAD` 起算（不含 base 分支后来发生的无关变更）并合并未跟踪文件；`--staged` 只读 index，用于提交前检查。

PR 的 `agentguard docs "$BASE_SHA"` 使用同一份门控：PR 若改动了代码，需把复核后 `agentguard confirm` 更新的 `.agentguard/docs.lock.json` 一并提交，否则退出 `1`。

外部 hook 接入是可选参考，见 [app/docs/docs/guide/hooks.md](app/docs/docs/guide/hooks.md)：Git 原生 hook、pre-commit 框架等直接调用 `agentguard docs --staged` 与 `agentguard tests --staged`（只读 index，退出码即结果）；pre-push 可调 `agentguard trigger delivery.verify`。AgentGuard 不安装、不托管 `.git/hooks`，也不实现自己的 hook 机制。

## 文档节点

`doc` 是一等节点：`paths` 指向文档，`refs` 指回 code 节点，`owner` 说明谁负责，`review` 说明何时复核。`locate` 的结果会用 `docs` 列出相关 doc 节点 ID；`doc` 不参与业务编排链。

## 外部 Agent 接入

[skills/agentguard](skills/agentguard/SKILL.md) 是给外部 Agent 的技能：检测 `.agentguard/`、按 `locate → show → trigger` 的顺序工作、维护派生物。把它链进运行时的技能目录即可随会话激活：

```sh
ln -s "$PWD/skills/agentguard" ~/.dsh/skills/agentguard   # 按实际运行时替换目录
```

## 安装

npm 包携带预编译的各平台二进制，安装后直接提供 `agentguard` 命令：

```sh
npm install -g agentguard
agentguard --help
```

支持 Linux、macOS、Windows 的 amd64 与 arm64。启动器按 `process.platform` / `process.arch` 选择对应二进制，不支持的平台会以退出码 `2` 报错。若没有 Go 工具链，用 npm 包即可；本仓库开发仍用 `go run ./cmd/agentguard`。

发布时，tag `v*` 触发 CI 复用交叉编译产物组装 npm 包并发布；tag 版本号必须与 `package.json` 一致。

### 从源码构建

```sh
go build -o ~/bin/agentguard ./cmd/agentguard
```

若要把本地产物打进 npm 包，先交叉编译各平台二进制到 `dist/agentguard_<os>_<arch>[.exe]`，再运行 `npm run assemble:binaries`。

## 定义与维护

图随项目存放在 `.agentguard/`，与代码一起纳入版本控制，不依赖外部服务或会话。JSON 是唯一可编辑的图定义；[交付编排图](.agentguard/delivery.verify.mmd)是从同一份定义生成的快照，不手改。

- `.agentguard/events.json`：事件 → 业务编排 ID。
- `.agentguard/nodes/<id>.json`：每个节点一个文件。结构字段描述连线与执行，知识字段描述这一层做事时必须知道的事。
- `.agentguard/paths.json`：从节点声明生成的索引，不手改。改路径或引用后，从根目录重新生成：

```sh
go run ./cmd/agentguard index > .agentguard/paths.json.tmp && mv .agentguard/paths.json.tmp .agentguard/paths.json
```

修改交付编排后，用下面的命令刷新快照；项目测试会检查快照是否缺失或过期：

```sh
go run ./cmd/agentguard graph delivery.verify > .agentguard/delivery.verify.mmd.tmp && mv .agentguard/delivery.verify.mmd.tmp .agentguard/delivery.verify.mmd
```

改动模块的 Agent 自己更新该模块节点的 `duty`、`boundary` 并同步 `summary`，无需人工补填。`check` 是显式的全图校验：检查类型、断链、路径归属冲突、缺知识字段和索引过期，不执行动作。

## 节点知识

每层都要带本层的知识字段，缺了会被 `check` 和 `show` 直接拒绝，不留兼容层：

| 层 | 结构字段 | 知识字段（必填，各 512 字节内） |
|---|---|---|
| `workflow` | `start` `steps` | `trigger` 何时该跑 · `gate` 通过与阻断的含义 |
| `business` | `refs` | `goal` 达成什么 · `accept` 怎样算做到 |
| `module` | `refs` | `duty` 负责什么 · `boundary` 不负责什么、改动禁区 |
| `code` | `paths` `command` `tools` `docs` `tests` | `entry` 从哪读起 · `verify` 该 command 在判定什么 |
| `doc` | `paths` `refs` | `owner` 谁负责 · `review` 何时复核 |

`summary` 是压成一行的结论，供 `locate`、`graph`、`trigger` 展示；知识字段是展开的判据，两者不重复同一件事。`body` 可选，放长尾知识，4096 字节内。以 `/` 结尾的路径表示目录。

## 验证与工具提示

验证分两处表达：`command` 是门禁实际执行的命令，`verify` 说明它判定什么。`tools` 只提示该范围还能用哪些外部验证工具——写通用命令行，不绑定具体执行者。治理图不做测试实现，只判定结果并给出工具线索，真正的验证由外部工具完成。

`tools` 仅 `code` 节点可声明，最多 32 项，每项非空且不超过 128 字节；其他层声明会被拒绝。

## 触发交付验证

```sh
go run ./cmd/agentguard trigger delivery.verify
```

本仓库的交付编排依次走 `validate → docs → tests → refs → lock → test`：先检查图定义与索引，再提醒复核代码变更对应的文档、检查测试同步与文档引用、检查确认记录，最后运行 Go 测试；触发器只解析实际执行到的业务分支。Git hook 或 CI 可以调用同一入口；AgentGuard 不安装、不托管 `.git/hooks`，由外部 hook 直接调用。`trigger` 会执行仓库声明的命令，只对可信仓库运行；无需 shell。使用构建后的二进制时，退出码 `0` 表示成功、`1` 表示流程阻断或路径未命中、`2` 表示用法或配置/执行错误。

## 安全与健壮性约定

以下行为由代码强制执行，改动时保持这些不变量（实现见对应文件）：

- `cmd/agentguard/refs.go`：Markdown 链接经 `repoLinkTarget` 解析，绝对路径、含 `..` 段、外部仓库与 Windows 风格路径穿越一律拒绝；站点根链接（如 `/guide/hooks`）按 `app/docs/docs` 解析并补 `.md`。
- `cmd/agentguard/lock.go`：确认记录以同目录临时文件 + `os.Rename` 原子写入，拒绝非 v1 版本；被删除的绑定文件按摘要变化处理，不硬失败。
- `cmd/agentguard/main.go`：`trigger` 只执行 allowlist 内的可执行文件（`go`/`true`/`false`），信号唤醒的子进程不被当作普通业务失败。
- `cmd/agentguard/gitcontext.go`：全部 git 调用集中到一个边界；每次解析仓库根与 git 目录后固定 `--git-dir` / `--work-tree`，并带 `-c core.hooksPath=/dev/null`、`-c core.fsmonitor=false`、`-c core.quotePath=false` 与 `GIT_OPTIONAL_LOCKS=0`，仓库内配置与钩子不能影响只读门禁；错误统一包装为可读文本且不泄漏原始 `fatal:`，非 git 目录的门禁退出 `2`。纯图命令不触发任何 git 调用。生成物 `.agentguard/docs.lock.json` 在 merge-base 与 `--staged` 变更集中都被排除，避免 `confirm` 单独触发门禁误报。
- `internal/graph/graph.go`：`Locate` 兼容无尾斜杠的目录路径，`Business` 用 `omitempty` 且按节点克隆以避免别名共享。
- `bin/agentguard.js`：启动器转发 SIGINT/SIGTERM 给子进程，退出码与信号按 128+signal 传播，错误输出先 flush 再设 `exitCode`。
- CI：PR 的不可信 checkout 不执行 `trigger delivery.verify`，docs 门禁的 base sha 通过 `env` 传入而非直接拼进 shell。

## 分支管理

三个层级，生命周期从长到短。`release` 是唯一固定主干分支，没有 `main`：

| 分支 | 命名 | 生命周期 | 职责 |
|---|---|---|---|
| `release` | 固定 | 长期 | 始终可发布的唯一主干；只接 `dev-MMDD` 与小改动 `feature/*` 的合并，不直接提交 |
| `dev-MMDD` | `dev-1215` | 中短期（一到数周） | 该阶段的集成分支，承载多个 `feature/*`；阶段结束合并回 `release` 并删除 |
| `feature/*` | `feature/docs-gate` | 短命（一两个工作日） | 从 `dev-MMDD` 或 `release` 切出，单一改动，合并后即删 |

流向：`feature/* → dev-MMDD → release → tag v* → Release`。小改动 `feature/*` 可直接合 `release`。`release` 是默认分支且受保护；`dev-MMDD` 与 `feature/*` 按需创建，用完删除。
