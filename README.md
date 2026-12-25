# Freshfish

<p align="center">
  <img src="app/docs/public/freshfish-logo.svg" alt="Freshfish" width="110">
</p>

<p align="center">
  <b>EN:</b> A small CLI that answers three questions about a repo: <i>Who owns this file? Which docs should I re-check after a code change? Did all the pre-delivery checks pass?</i><br>
  <b>中文：</b> 一个小命令行工具，只回答仓库里的三个问题：<i>这个文件归谁管？改完代码该复查哪些文档？交付前的检查都过了吗？</i>
</p>

<p align="center">
  <a href="https://github.com/NoelOrin/Freshfish/actions/workflows/build.yml"><img src="https://github.com/NoelOrin/Freshfish/actions/workflows/build.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/NoelOrin/Freshfish/actions/workflows/docs.yml"><img src="https://github.com/NoelOrin/Freshfish/actions/workflows/docs.yml/badge.svg" alt="Docs"></a>
  <a href="https://www.npmjs.com/package/freshfish"><img src="https://img.shields.io/npm/v/freshfish" alt="npm version"></a>
  <img src="https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go" alt="Go 1.24+">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="MIT license"></a>
</p>

<p align="center">
  <a href="https://noelorin.github.io/Freshfish/">Docs / 文档站</a> · 
  <a href="https://www.npmjs.com/package/freshfish">npm</a> · 
  <a href="https://github.com/NoelOrin/Freshfish/releases">Releases / 下载</a> · 
  <a href="https://github.com/NoelOrin/Freshfish/issues">Issues</a>
</p>

*English comes first in every section; Chinese follows. / 每节先英文，后中文。*

## Contents / 目录

- [What it does](#what-it-does) · 它到底解决什么
- [Features](#features) · 能帮你做什么
- [Install](#install) · 装一下
- [Quick start](#quick-start) · 上手试试
- [A day in the life](#a-day-in-the-life) · 改了代码之后
- [How it works](#how-it-works) · 规则存在哪
- [For AI agents](#for-ai-agents) · 给 AI Agent 用
- [Go deeper](#go-deeper) · 想看更细的
- [Node knowledge](#node-knowledge) · 节点知识
- [Safety and robustness](#safety-and-robustness) · 安全与健壮性约定
- [Branching](#branching) · 分支管理
- [Releases](#releases) · 发布
- [Contributing](#contributing) · 一起改
- [License](#license) · 许可

## What it does

**EN:** In a repo worked on by people and AI agents, three things tend to get lost: who is responsible for a file, which docs went stale when code changed, and whether the final checks actually ran. Freshfish writes those answers into a small set of files inside the repo (`.freshfish/`) and gives you one `freshfish` command to ask them. Think of it as **a map plus a checklist**: the map says who owns what, the checklist says what has to be true before you ship.

**中文：** 一个仓库里人和 AI 一起改，最容易丢三件事：这个文件谁负责、代码改了哪些文档没跟上、交付前的检查到底跑没跑。Freshfish 把这些答案写进仓库里的几份小文件（`.freshfish/`），你用一个 `freshfish` 命令就能查。可以理解成 **一张地图 + 一张清单**：地图告诉你谁管什么，清单告诉你放行前哪些条件必须成立。

## Features

| English | 中文 |
|---|---|
| **Ownership on demand** — point at any file (even a brand-new one) and get its module, responsibility, and boundaries. | **随查随知归属** —— 指任意文件（包括还没建的新文件），就能看到所属模块、负责什么、不碰什么。 |
| **Docs review reminders** — on code changes, hands the related docs and their owners to you or your agent, and asks for a confirmation. | **文档复核提醒** —— 代码一改，就把相关文档和负责人摆到你或 Agent 面前，确认「我看过了」才放行。 |
| **Checks that fit together** — test sync, doc links, confirmation record, and the full delivery gate all read the same map. | **互相咬合的检查** —— 测试同步、文档链接、确认记录、交付门禁读的都是同一张图。 |
| **Ready for AI agents** — ships a skill that teaches agents to ask the map first instead of dumping the whole repo into context. | **为 AI Agent 准备好** —— 自带技能，让 Agent 先查地图，而不是把整个仓库塞进上下文。 |
| **Small and self-contained** — one Go binary, no server, no Git hook installation, no source/AST scanning, no doc-quality scoring. | **小而独立** —— 单个 Go 程序，不连服务、不装 Git hook、不扫描源码或 AST、不给文档打分。 |
| **Cross-platform** — prebuilt binaries for Linux, macOS, Windows on amd64 and arm64, published to npm and GitHub Releases. | **跨平台** —— Linux / macOS / Windows 的 amd64 与 arm64 预编译程序，发到 npm 和 GitHub Releases。 |

## Install

**EN:** Easiest way — the npm package already includes the prebuilt binaries, so you don't need Go:

**中文：** 最省事的方式：npm 包已经带上预编译程序，不用装 Go：

```sh
npm install -g freshfish
freshfish --help
```

**EN:** Or download a binary directly from [GitHub Releases](https://github.com/NoelOrin/Freshfish/releases). Working on this repo itself (Go 1.24+)? Use `go run ./cmd/freshfish` or build locally:

**中文：** 也可以直接从 [GitHub Releases](https://github.com/NoelOrin/Freshfish/releases) 下载对应平台的程序。在本仓库开发（Go 1.24+）？用 `go run ./cmd/freshfish`，或自己编译：

```sh
go build -o ~/bin/freshfish ./cmd/freshfish
```

## Quick start

**EN:** Run these from the repo root. Each command reads only the small piece it needs — it never dumps the whole map or scans your source code.

**中文：** 在仓库根目录运行。每条命令只读自己需要的那一小块，不会把整张图倒出来，也不扫描源码。

```sh
freshfish locate cmd/freshfish/docs.go   # 这个文件归谁管？ / who owns this file?
freshfish show module.docs               # 把这一块讲清楚 / explain this one piece
freshfish docs HEAD                      # 我改的代码要复查哪些文档？ / which docs need a look?
freshfish trigger delivery.verify        # 交付前的检查跑一遍 / run the full checklist
```

**EN:** For example, `locate cmd/freshfish/docs.go` prints one line of JSON: `code.docs`, its module `module.docs`, and the flows that use it. You only need to remember three things: **locate tells you where to look, show reads one entry at a time, trigger runs the checks**. For many paths at once, use `locate-many <path>...`.

**中文：** 比如 `locate cmd/freshfish/docs.go` 只回一行 JSON：`code.docs`、所属模块 `module.docs`、以及会用到它的流程。记住三句话就够了：**locate 告诉你去哪看，show 一次看一条，trigger 跑检查**。要一次查很多路径就用 `locate-many <path>...`。

## A day in the life

**EN:** This is the everyday flow — no surprises:

**中文：** 日常就是这么四步，没什么意外：

1. **EN:** You change some code. / **中文：** 你改了代码。
2. **EN:** Run `freshfish docs HEAD` (or `freshfish docs --staged` before committing). It prints the docs tied to that code, who owns them, and what the module is responsible for. / **中文：** 跑 `freshfish docs HEAD`（提交前可跑 `freshfish docs --staged`）。它会列出对应的文档、文档负责人，以及这块代码的职责。
3. **EN:** Open those docs and decide: update them if they no longer match, leave them alone if they don't need changes. Then run `freshfish confirm` to say "checked". / **中文：** 打开这些文档看一眼：对不上就改，不用改就保持原样；然后跑 `freshfish confirm`，记下「我看过了」。
4. **EN:** Before delivery, run `freshfish trigger delivery.verify`. It checks the map, reminds about docs, checks that tests were updated alongside code, checks doc links and the confirmation record, then runs Go tests. / **中文：** 交付前跑 `freshfish trigger delivery.verify`：检查地图、提醒文档复核、看测试有没有跟着改、看文档链接和确认记录，最后跑 Go 测试。

**EN:** The key point: **it does not force you to edit docs — it just makes sure you don't forget to look.** If you changed code, commit the updated confirmation file (`.freshfish/docs.lock.json`) with it, otherwise the check in CI will stop you.

**中文：** 重点就一句：**它不逼你改文档，只确保你没忘看。** 改了代码就把更新后的确认文件（`.freshfish/docs.lock.json`）一起提交，否则 CI 里的检查会拦住。

## How it works

**EN:** Everything lives in `.freshfish/` right next to the code, so it is versioned with the repo and needs no server. The four layers are just a chain of questions: an **event** ("deliver this") points to **steps**, each step is a **check**, and each check points to the **code** it covers plus the docs and tests that go with it. `freshfish check` validates the whole map without running anything.

**中文：** 全部放在代码旁边的 `.freshfish/` 里，跟着仓库一起进版本库，不需要任何服务器。四层其实就是一条问题链：**事件**（「要交付了」）指向**步骤**，每一步是一项**检查**，每项检查写着覆盖哪些**代码**、配套哪些文档和测试。`freshfish check` 只体检整张图，不执行任何动作。

**EN:** JSON definitions are the only files you edit. `.freshfish/paths.json` (path index) and `.freshfish/delivery.verify.mmd` (diagram) are generated from them — never edit by hand. If a module's job changes, update that module's note in `.freshfish/nodes/` along with the code.

**中文：** 只有 JSON 定义需要手改；`.freshfish/paths.json`（路径索引）和 `.freshfish/delivery.verify.mmd`（流程图）都是生成的，别手动改。模块的职责变了，就顺手在 `.freshfish/nodes/` 里把该模块的说明一起改掉。

## For AI agents

**EN:** [skills/freshfish/SKILL.md](skills/freshfish/SKILL.md) is a ready-made skill for external agents: spot `.freshfish/`, look up ownership with `locate`, read one node at a time with `show`, and run `trigger` before finishing. Link it into your runtime's skill directory:

**中文：** [skills/freshfish/SKILL.md](skills/freshfish/SKILL.md) 是给外部 Agent 用的技能：发现 `.freshfish/` 后，用 `locate` 查归属、用 `show` 一次读一条、收尾前跑 `trigger`。把它链进运行时的技能目录即可：

```sh
ln -s "$PWD/skills/freshfish" ~/.dsh/skills/freshfish   # 按实际运行时替换目录 / adjust for your runtime
```

## Go deeper

| English | 中文 |
|---|---|
| [All commands](app/docs/guide/commands.md) · [Docs review gate](app/docs/guide/doc-gate.md) · [Four-layer model](app/docs/guide/governance.md) | [全部命令](app/docs/guide/commands.md) · [文档复核门控](app/docs/guide/doc-gate.md) · [四层模型](app/docs/guide/governance.md) |
| [Optional Git hooks](app/docs/guide/hooks.md) · [Docs site source](app/docs/README.md) · [Benchmarks](eval/README.md) | [可选 Git hook 接入](app/docs/guide/hooks.md) · [文档站](app/docs/README.md) · [性能评测](eval/README.md) |

**EN:** The [docs site](https://noelorin.github.io/Freshfish/) is rebuilt and deployed when a release tag `vX.Y.Z` is pushed; RC tags do not update it.

**中文：** 推送正式版 `vX.Y.Z` 标签时 CI 会重建并部署[文档站](https://noelorin.github.io/Freshfish/)；RC 标签不更新。

<a id="节点知识"></a>

## Node knowledge

**EN:** Every node has to say two things: how it connects to other nodes, and what someone working on it must know. The "knowledge" fields below are required — `check` and `show` reject a node that is missing them. `summary` is the one-line takeaway shown by `locate` / `graph` / `trigger`; `body` is optional for longer notes.

**中文：** 每个节点都要交代两件事：它和谁相连，以及动手时必须知道什么。下面这些「知识字段」是必填的，缺了 `check` 和 `show` 会直接拒绝。`summary` 是 `locate` / `graph` / `trigger` 里展示的一句话结论；`body` 可选，用来放更长的说明。

| Layer / 层 | What it must state / 必须写清楚 |
|---|---|
| `workflow` | When to run, and what pass / block means · `trigger`, `gate`（何时跑；怎样算通过、怎样算拦住） |
| `business` | What this check is for, and how to know it succeeded · `goal`, `accept`（想达成什么；怎样算做到） |
| `module` | What it owns, and what it must not touch · `duty`, `boundary`（负责什么；不负责什么） |
| `code` | Where to start reading, and what the check decides · `entry`, `verify`（从哪读起；命令在判定什么） |
| `doc` | Who owns the doc, and when to re-check it · `owner`, `review`（谁负责；何时复核） |

<a id="安全与健壮性约定"></a>

## Safety and robustness

**EN:** These rules are enforced by code; anyone changing the implementation should keep them. / **中文：** 这些规则由代码强制执行，改动实现时不要破坏：

| English | 中文 |
|---|---|
| Links in docs are checked against the repo; path traversal, absolute paths, and cross-repo links are refused. | 文档里的链接只按本仓库解析，拒绝路径穿越、绝对路径和跨仓库链接。 |
| The "I checked" record is written atomically, and any change to the files it covers invalidates it. | 「我看过了」的确认记录原子写入；覆盖的文件一变，记录就失效，需要重新确认。 |
| `trigger` only runs a short allowlist of commands, never through a shell, and only on trusted repos. | `trigger` 只执行白名单内的命令、不经 shell，且只对可信仓库运行。 |
| All Git calls go through one isolated boundary, so repo hooks and config can't interfere with read-only checks; pure map commands don't call Git at all. | 所有 Git 调用走同一个隔离入口，仓库里的钩子和配置影响不了只读检查；纯查图命令完全不调用 Git。 |
| Untrusted PRs in CI never run the delivery gate; the base branch name is passed safely via `env`. | CI 中不可信 PR 不执行交付门禁；base 分支名通过 `env` 安全传入，不拼进 shell。 |
| The launcher forwards Ctrl-C / termination signals to the child and preserves the exit status. | 启动器把 Ctrl-C / 终止信号转发给子进程，并保留退出码。 |

**EN:** Implementation details (file by file): `cmd/freshfish/refs.go`, `cmd/freshfish/lock.go`, `cmd/freshfish/main.go`, `cmd/freshfish/gitcontext.go`, `internal/graph/graph.go`, `bin/freshfish.js`.

**中文：** 按文件查看实现：`cmd/freshfish/refs.go`、`cmd/freshfish/lock.go`、`cmd/freshfish/main.go`、`cmd/freshfish/gitcontext.go`、`internal/graph/graph.go`、`bin/freshfish.js`。

<a id="分支管理"></a>

## Branching

**EN:** Three levels, longest-lived first. `release` is the only permanent trunk — there is no `main`. / **中文：** 三个层级，从长命到短命。`release` 是唯一固定主干，没有 `main`。

| Branch / 分支 | English | 中文 |
|---|---|---|
| `release` | Fixed, long-lived. Always releasable; takes merges from `dev-MMDD` and small `feature/*`, no direct commits. | 固定、长期。始终可发布；只接 `dev-MMDD` 和小改动 `feature/*` 的合并，不直接提交。 |
| `dev-MMDD` (e.g. `dev-1215`) | A stage's integration branch (one to several weeks), carrying several `feature/*`; merged back to `release` and deleted when the stage ends. | 某阶段的集成分支（一到数周），承载多个 `feature/*`；阶段结束合并回 `release` 并删除。 |
| `feature/*` (e.g. `feature/docs-gate`) | Short-lived (1–2 days) one-change branch off `dev-MMDD` or `release`; deleted after merge. | 短命（一两个工作日）的单一改动分支，从 `dev-MMDD` 或 `release` 切出，合并后即删。 |

**EN:** Flow: `feature/* → dev-MMDD → release → tag vX.Y.Z[-rc.N] → Release`. Small `feature/*` changes can go straight to `release`. `release` is the protected default branch.

**中文：** 流向：`feature/* → dev-MMDD → release → tag vX.Y.Z[-rc.N] → Release`。小改动 `feature/*` 可直接合 `release`。`release` 是受保护的默认分支；其他分支按需创建、用完删除。

## Releases

**EN:** Tag `vX.Y.Z` or `vX.Y.Z-rc.N` on `release` to trigger CI: it assembles and publishes the npm package and uploads binaries to GitHub Releases. The version must match [package.json](package.json) (see [scripts/release-meta.js](scripts/release-meta.js)). Stable versions go to npm `latest`; RCs go to the `rc` tag (`npm install freshfish@rc`) and are marked as GitHub prereleases.

**中文：** 在 `release` 上切 `vX.Y.Z` 或 `vX.Y.Z-rc.N` 标签触发 CI：组装并发布 npm 包，同时把各平台二进制传到 GitHub Releases。版本号要与 [package.json](package.json) 一致（见 [scripts/release-meta.js](scripts/release-meta.js)）。正式版发到 `latest`；RC 发到 `rc` 标签（`npm install freshfish@rc`），并在 GitHub 标为 prerelease。

## Contributing

**EN:** Issues and pull requests are welcome. Before opening a PR, read [AGENTS.md](AGENTS.md) and run the same checks CI runs:

**中文：** 欢迎提 Issue 和 PR。提交前请先读 [AGENTS.md](AGENTS.md)，并跑一遍 CI 用的检查：

```sh
freshfish docs --staged
freshfish tests --staged
freshfish trigger delivery.verify
```

**EN:** If you touch code that is bound to docs, update those docs (or confirm they don't need changes) and include `.freshfish/docs.lock.json` in the PR. See [Branching](#branching) for where to branch from.

**中文：** 如果改了绑定文档的代码，记得同步文档（或确认无需改动），并把 `.freshfish/docs.lock.json` 一起放进 PR。从哪个分支切出来看 [Branching / 分支管理](#branching)。

## License

MIT — see [LICENSE](LICENSE). / **中文：** MIT，见 [LICENSE](LICENSE)。
