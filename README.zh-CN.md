# Freshfish

<p align="center">
  <img src="app/docs/public/freshfish-logo.svg" alt="Freshfish" width="110">
</p>

<p align="center">
  一个小命令行工具，只回答仓库里的三个问题：<i>这个文件归谁管？改完代码该复查哪些文档？交付前的检查都过了吗？</i>
</p>

<p align="center">
  <a href="README.md">English</a> · 
  <a href="https://noelorin.github.io/Freshfish/">文档站</a> · 
  <a href="https://www.npmjs.com/package/freshfish">npm</a> · 
  <a href="https://github.com/NoelOrin/Freshfish/releases">Releases / 下载</a> · 
  <a href="https://github.com/NoelOrin/Freshfish/issues">Issues</a>
</p>

<p align="center">
  <a href="https://github.com/NoelOrin/Freshfish/actions/workflows/build.yml"><img src="https://github.com/NoelOrin/Freshfish/actions/workflows/build.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/NoelOrin/Freshfish/actions/workflows/docs.yml"><img src="https://github.com/NoelOrin/Freshfish/actions/workflows/docs.yml/badge.svg" alt="Docs"></a>
  <a href="https://www.npmjs.com/package/freshfish"><img src="https://img.shields.io/npm/v/freshfish" alt="npm version"></a>
  <img src="https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go" alt="Go 1.24+">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="MIT license"></a>
</p>

## 目录

- [它到底解决什么](#它到底解决什么)
- [能帮你做什么](#能帮你做什么)
- [装一下](#装一下)
- [上手试试](#上手试试)
- [改了代码之后](#改了代码之后)
- [规则存在哪](#规则存在哪)
- [给 AI Agent 用](#给-ai-agent-用)
- [想看更细的](#想看更细的)
- [节点知识](#节点知识)
- [安全与健壮性约定](#安全与健壮性约定)
- [分支管理](#分支管理)
- [发布](#发布)
- [一起改](#一起改)
- [许可](#许可)

## 它到底解决什么

一个仓库里人和 AI 一起改，最容易丢三件事：这个文件谁负责、代码改了哪些文档没跟上、交付前的检查到底跑没跑。Freshfish 把这些答案写进仓库里的几份小文件（`.freshfish/`），你用一个 `freshfish` 命令就能查。可以理解成 **一张地图 + 一张清单**：地图告诉你谁管什么，清单告诉你放行前哪些条件必须成立。

它**不是** AI Agent：不替你读文档内容、不给文档打分、不扫描源码或 AST、不安装 Git hook、不连任何外部服务。

## 能帮你做什么

- **随查随知归属** —— 指任意文件（包括还没建的新文件），就能看到所属模块、负责什么、不碰什么。
- **文档与测试复核提醒** —— 代码一改，就把相关文档、绑定测试、受依赖影响的 code 以及负责人摆到你或 Agent 面前，并要求按 code 确认。
- **互相咬合的检查** —— 带 `changedFiles`/`changedDocs`/`changedTests`/`impactedBy` 的文档/测试门禁、文档链接、未绑定文档检测、按 code 的确认记录与 `verify`，以及完整交付门禁，读的都是同一张图。
- **为 AI Agent 准备好** —— 自带技能，让 Agent 先查地图，而不是把整个仓库塞进上下文。
- **小而独立** —— 单个 Go 程序，不连服务、不装 Git hook、不扫描源码或 AST、不给文档打分。
- **跨平台** —— Linux / macOS / Windows 的 amd64 与 arm64 预编译程序，发到 npm 和 GitHub Releases。

## 装一下

最省事的方式：npm 包自带预编译程序，不用装 Go：

```sh
npm install -g freshfish
freshfish --help
```

也可以直接从 [GitHub Releases](https://github.com/NoelOrin/Freshfish/releases) 下载对应平台的程序。在本仓库开发（Go 1.24+）？用 `go run ./cmd/freshfish`，或自己编译：

```sh
go build -o ~/bin/freshfish ./cmd/freshfish
```

## 上手试试

在仓库根目录运行。每条命令只读自己需要的那一小块，不会把整张图倒出来，也不扫描源码。

```sh
freshfish locate cmd/freshfish/docs.go   # 这个文件归谁管？
freshfish show module.docs               # 把这一块讲清楚
freshfish docs --auto                    # 我改的代码要复查哪些文档？（CI/推送基线）
freshfish trigger delivery.verify        # 交付前的检查跑一遍
```

比如 `locate cmd/freshfish/docs.go` 只回一行 JSON：`code.docs`、所属模块 `module.docs`、以及会用到它的流程。记住三句话就够了：**locate 告诉你去哪看，show 一次看一条，trigger 跑检查**。要一次查很多路径就用 `locate-many <path>...`。

`docs` 与 `tests` 的第一个参数接受 `<base>`、`--staged` 或 `--auto`。`--auto` 的基线解析顺序为：`FRESHFISH_BASE`（空白或纯空格视为未设置）、当前分支上游 `@{upstream}`、配置 `baseRef`；三者都不可用时退出 `2`。报告的 `base` 字段是实际解析出的基线。

全部命令、退出码和示例用 `freshfish help` 查看；单个命令的详细说明用 `freshfish help <command>`（或 `freshfish <command> --help`）。

## 改了代码之后

日常就是这么四步，没什么意外：

1. 你改了代码。
2. 跑 `freshfish docs HEAD`（提交前可跑 `freshfish docs --staged`，CI 或推送时用 `freshfish docs --auto`）。它会列出对应的文档、文档负责人，以及这块代码的职责。
3. 打开这些文档看一眼：对不上就改，不用改就保持原样。跑 `freshfish tests HEAD` 会同样提醒你复核绑定的测试，但不要求测试文件必须改动。然后按名字确认复核过的 code，例如 `freshfish confirm code.docs code.docs-tests`。每个 code 一份记录；同一份记录同时覆盖该 code 绑定的文档与测试，摘要还包含其 `dependsOn` 传递闭包内所有 code 的归属文件。
4. 交付前跑 `freshfish trigger delivery.verify`：校验治理图、跑文档/测试门禁、检查文档链接与每个 Markdown 是否已绑定、对按 code 的确认记录跑 `verify`，最后跑 Go 测试。

重点就一句：**它不逼你改文档或测试，只确保你没忘看。** 改了代码就把复核过的 code 对应的确认文件（`.freshfish/confirmations/<code>.json`）一起提交，否则 `verify` 步和 CI 门禁会拦住。`verify` 只读：检查每个绑定了文档或测试的 code，本身不写任何记录。

### 变更分类与依赖传播

每个变更文件按优先级分类：绑定在某 code `docs` 中的路径计入 `changedDocs`；否则绑定在某 code `tests` 中的路径计入 `changedTests`；否则能被归属到某 code 的路径计入直接源码变更 `changedFiles`。没有 `*_test.go` 特判：被归属但未绑定的测试文件算源码变更。文档/测试绑定的变更不传播；只有直接源码变更作为种子，沿 `dependsOn` 反向边传播——若 B `dependsOn` A，A 的源码变更会把 A 列入 B 的 `impactedBy`，B 的文档/测试门禁随之要求确认。

### 仓库配置

`.freshfish/config.json` 可选且严格解码（拒绝未知字段）：

- `docsSiteRoot`（仓库相对路径，如 `"app/docs"`）：把 `/guide/hooks` 这类站点根链接解析到该目录下，无扩展名时补 `.md`；未配置时站点根链接按非本仓链接跳过。
- `baseRef`：`--auto` 的最后回退基线。
- `ignore`（最多 128 个 glob 模式）：只收窄 `refs` 对 `unowned`、`unbound` 与 Markdown 链接扫描的文件全集；不影响 docs/tests 声明存在性校验、路径归属与确认摘要。

`refs` 扫描链接时跳过 Markdown 围栏代码块（```` ``` ```` 与 `~~~`）和行内代码 span，避免把示例代码里的路径误判为链接。

## 规则存在哪

全部放在代码旁边的 `.freshfish/` 里，跟着仓库一起进版本库，不需要任何服务器。四层其实就是一条问题链：**事件**（「要交付了」）指向**步骤**，每个步骤显式指定要执行的 **code**，每项检查写着覆盖哪些代码、配套哪些文档和测试。一个模块可以拥有多个 code（`module.refs` 是 1–128 的列表），工作流步骤显式选择其业务所属模块拥有的某个 code。`freshfish check` 只体检整张图，不执行任何动作。

code 的归属路径支持字面文件、以 `/` 结尾的目录前缀和 glob（`*`、`?`、`**`、`**/`）；匹配优先级为精确文件 > 最长目录前缀 > glob（字面字符更多者优先）。`code.dependsOn` 声明依赖：B 依赖 A 时，A 的变更会传播到 B 的复核范围与确认摘要。

只有 JSON 定义需要手改；`.freshfish/paths.json`（路径索引）、`.freshfish/delivery.verify.mmd`（流程图）和 `.freshfish/confirmations/<code>.json`（`confirm` 写入的按 code 记录）都是生成或机器写入的，别手动改索引和图。模块的职责变了，就顺手在 `.freshfish/nodes/` 里把该模块的说明一起改掉。

## 给 AI Agent 用

[skills/freshfish/SKILL.md](skills/freshfish/SKILL.md) 是给外部 Agent 用的技能：发现 `.freshfish/` 后，用 `locate` 查归属、用 `show` 一次读一条、收尾前跑 `trigger`。把它链进运行时的技能目录即可：

```sh
ln -s "$PWD/skills/freshfish" ~/.dsh/skills/freshfish   # 按实际运行时替换目录
```

## 想看更细的

- [全部命令](app/docs/guide/commands.md)
- [文档复核门控](app/docs/guide/doc-gate.md)
- [四层模型](app/docs/guide/governance.md)
- [可选 Git hook 接入](app/docs/guide/hooks.md)
- [文档站源码](app/docs/README.md) · [在线文档站](https://noelorin.github.io/Freshfish/)
- [性能评测](eval/README.md)

推送正式版 `vX.Y.Z` 标签时 CI 会重建并部署[文档站](https://noelorin.github.io/Freshfish/)；RC 标签不更新。

## 节点知识

每个节点都要交代两件事：它和谁相连，以及动手时必须知道什么。下面这些「知识字段」是必填的，缺了 `check` 和 `show` 会直接拒绝。`summary` 是 `locate` / `graph` / `trigger` 里展示的一句话结论；`body` 可选，用来放更长的说明。

| 层 | 必须写清楚 |
|---|---|
| `workflow` | 何时跑；怎样算通过、怎样算拦住 · `trigger`、`gate` |
| `business` | 想达成什么；怎样算做到 · `goal`、`accept` |
| `module` | 负责什么；不负责什么 · `duty`、`boundary` |
| `code` | 从哪读起；命令在判定什么 · `entry`、`verify` |
| `doc` | 谁负责；何时复核 · `owner`、`review` |

结构上限（由 `check` 校验）：各列表（`refs`、`steps`、`paths`、`docs`、`tests`、`dependsOn`、`command`）最多 128 项；`tools` 最多 64 项；`summary` ≤ 2048 字节；知识字段 ≤ 4096 字节；`body` ≤ 16384 字节；单条工具提示 ≤ 256 字节；节点文件与配置文件 ≤ 65536 字节。每个 `code` 节点必须显式包含 `docs` 和 `tests` 两个 JSON 键（空数组是合法的「无绑定」声明）；`paths` 必填，`command` 可省略，但被工作流步骤引用的 code 必须声明。code 的可选字段有 `dependsOn`、`dir`（仓库相对的工作目录）和 `timeout`（正的 Go duration，如 `"2m"`）。一个 `module` 拥有 1–128 个 code，每个 code 只能有一个所属模块；工作流步骤的 `code` 必须是该步骤业务所属模块拥有、且声明了 `command` 的 code。

## 安全与健壮性约定

这些规则由代码强制执行，改动实现时不要破坏：

- 文档链接只按本仓库解析，拒绝路径穿越、绝对路径和跨仓库链接。站点根链接（`/...`）仅在配置了 `docsSiteRoot` 时校验，扫描链接时跳过代码围栏与行内代码；`ignore` 只收窄 `refs` 扫描，不影响声明存在性、归属与摘要。
- 每个按 code 的确认记录（`.freshfish/confirmations/<code>.json`）原子写入（临时文件 + fsync + rename）。摘要覆盖该 code 的归属文件、`dependsOn` 传递闭包内 code 的归属文件以及它自己的绑定文档/测试；覆盖范围内任一变更都会让记录失效。确认记录本身从变更集和摘要中排除，确认动作不会让门禁漂移。`verify` 只读：记录缺失或摘要不符退出 1，记录损坏退出 2。
- `trigger` 直接执行每个步骤 code 的 `command`，不经 shell。生效 allowlist = 内置集合 `{go, true, false}` ∪ 用户配置文件（`os.UserConfigDir()/freshfish/config.json` 的 `allow` 字段）∪ 环境变量 `FRESHFISH_ALLOW`（逗号分隔）；仓库配置（含 `.freshfish/config.json`）永远不能扩大命令授权。超时按步骤失败处理（打印 `step <id>: timeout`，blocked 退出 1）；未授权命令、可执行文件缺失、`dir` 非法或不存在、外部取消退出 2。
- 所有 Git 调用走同一个隔离入口，仓库里的钩子和配置影响不了只读检查；纯查图命令完全不调用 Git。
- CI 中不可信 PR 不执行交付门禁；PR 的 docs/tests 门禁通过 `env` 显式传入 `BASE_SHA`。push/tag 的交付运行在 `github.event.before` 非空且不是 40 个 0 时导出 `FRESHFISH_BASE`，否则不设置，由 `--auto` 回退到上游或 `baseRef`。
- 启动器把 Ctrl-C / 终止信号转发给子进程，并保留退出码。

按文件查看实现：`cmd/freshfish/refs.go`、`cmd/freshfish/confirm.go`、`cmd/freshfish/allow.go`、`cmd/freshfish/markdown.go`、`cmd/freshfish/sync.go`、`cmd/freshfish/main.go`、`cmd/freshfish/gitcontext.go`、`internal/graph/graph.go`、`internal/graph/pattern.go`、`internal/graph/config.go`、`bin/freshfish.js`。

## 分支管理

三个层级，从长命到短命。`release` 是唯一固定主干，没有 `main`。

| 分支 | 生命周期 | 职责 |
|---|---|---|
| `release` | 固定、长期 | 始终可发布；只接 `dev-MMDD` 和小改动 `feature/*` 的合并，不直接提交。 |
| `dev-MMDD`（如 `dev-1215`） | 一到数周 | 某阶段的集成分支，承载多个 `feature/*`；阶段结束合并回 `release` 并删除。 |
| `feature/*`（如 `feature/docs-gate`） | 一两个工作日 | 单一改动分支，从 `dev-MMDD` 或 `release` 切出，合并后即删。 |

流向：`feature/* → dev-MMDD → release → tag vX.Y.Z[-rc.N] → Release`。小改动 `feature/*` 可直接合 `release`。`release` 是受保护的默认分支；其他分支按需创建、用完删除。

## 发布

在 `release` 上切 `vX.Y.Z` 或 `vX.Y.Z-rc.N` 标签触发 CI：组装并发布 npm 包，同时把各平台二进制传到 GitHub Releases。版本号要与 [package.json](package.json) 一致（见 [scripts/release-meta.js](scripts/release-meta.js)）。正式版发到 `latest`；RC 发到 `rc` 标签（`npm install freshfish@rc`），并在 GitHub 标为 prerelease。

## 一起改

欢迎提 Issue 和 PR。提交前请先读 [AGENTS.md](AGENTS.md)，并跑一遍 CI 用的检查：

```sh
freshfish docs --staged
freshfish tests --staged
freshfish refs
freshfish confirm <code>...   # 逐个点名复核过的 code
freshfish verify
freshfish trigger delivery.verify
```

如果改了绑定文档的代码，记得同步文档（或确认无需改动），并把对应 code 的 `.freshfish/confirmations/<code>.json` 确认记录一起放进 PR。新增的 Markdown 文档必须有归属并绑定到某个 code 节点的 `docs`，否则 `freshfish refs` 会把它列为 `unowned` / `unbound`。从哪个分支切出来看 [分支管理](#分支管理)。

本地 Git hook 用 [lefthook](https://lefthook.dev/) 管理。克隆后执行 `lefthook install`（或在仓库里 `npm install`，`prepare` 脚本会代装）。hook 只负责触发 CLI 检测，具体策略交给 Agent：`pre-commit` 跑 `freshfish docs --staged`、`freshfish tests --staged` 与 `freshfish refs`，`pre-push` 跑 `freshfish trigger delivery.verify`。hook 里经 `go run ./cmd/freshfish` 调用这些门禁。

## 许可

MIT，见 [LICENSE](LICENSE)。
