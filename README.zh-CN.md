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
- **文档复核提醒** —— 代码一改，就把相关文档和负责人摆到你或 Agent 面前，确认「我看过了」才放行。
- **互相咬合的检查** —— 测试同步、文档链接、确认记录、交付门禁读的都是同一张图。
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
freshfish docs HEAD                      # 我改的代码要复查哪些文档？
freshfish trigger delivery.verify        # 交付前的检查跑一遍
```

比如 `locate cmd/freshfish/docs.go` 只回一行 JSON：`code.docs`、所属模块 `module.docs`、以及会用到它的流程。记住三句话就够了：**locate 告诉你去哪看，show 一次看一条，trigger 跑检查**。要一次查很多路径就用 `locate-many <path>...`。

全部命令、退出码和示例用 `freshfish help` 查看；单个命令的详细说明用 `freshfish help <command>`（或 `freshfish <command> --help`）。

## 改了代码之后

日常就是这么四步，没什么意外：

1. 你改了代码。
2. 跑 `freshfish docs HEAD`（提交前可跑 `freshfish docs --staged`）。它会列出对应的文档、文档负责人，以及这块代码的职责。
3. 打开这些文档看一眼：对不上就改，不用改就保持原样；然后跑 `freshfish confirm`，记下「我看过了」。
4. 交付前跑 `freshfish trigger delivery.verify`：检查地图、提醒文档复核、看测试有没有跟着改、看文档链接和确认记录，最后跑 Go 测试。

重点就一句：**它不逼你改文档，只确保你没忘看。** 改了代码就把更新后的确认文件（`.freshfish/docs.lock.json`）一起提交，否则 CI 里的检查会拦住。

## 规则存在哪

全部放在代码旁边的 `.freshfish/` 里，跟着仓库一起进版本库，不需要任何服务器。四层其实就是一条问题链：**事件**（「要交付了」）指向**步骤**，每一步是一项**检查**，每项检查写着覆盖哪些**代码**、配套哪些文档和测试。`freshfish check` 只体检整张图，不执行任何动作。

只有 JSON 定义需要手改；`.freshfish/paths.json`（路径索引）和 `.freshfish/delivery.verify.mmd`（流程图）都是生成的，别手动改。模块的职责变了，就顺手在 `.freshfish/nodes/` 里把该模块的说明一起改掉。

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

## 安全与健壮性约定

这些规则由代码强制执行，改动实现时不要破坏：

- 文档里的链接只按本仓库解析，拒绝路径穿越、绝对路径和跨仓库链接。
- 「我看过了」的确认记录原子写入；覆盖的文件一变，记录就失效，需要重新确认。
- `trigger` 只执行白名单内的命令、不经 shell，且只对可信仓库运行。
- 所有 Git 调用走同一个隔离入口，仓库里的钩子和配置影响不了只读检查；纯查图命令完全不调用 Git。
- CI 中不可信 PR 不执行交付门禁；base 分支名通过 `env` 安全传入，不拼进 shell。
- 启动器把 Ctrl-C / 终止信号转发给子进程，并保留退出码。

按文件查看实现：`cmd/freshfish/refs.go`、`cmd/freshfish/lock.go`、`cmd/freshfish/main.go`、`cmd/freshfish/gitcontext.go`、`internal/graph/graph.go`、`bin/freshfish.js`。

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
freshfish trigger delivery.verify
```

如果改了绑定文档的代码，记得同步文档（或确认无需改动），并把 `.freshfish/docs.lock.json` 一起放进 PR。从哪个分支切出来看 [分支管理](#分支管理)。

本地 Git hook 用 [lefthook](https://lefthook.dev/) 管理。克隆后执行 `lefthook install`（或在仓库里 `npm install`，`prepare` 脚本会代装）：`pre-commit` 跑 `freshfish docs --staged` 与 `freshfish tests --staged`，`pre-push` 跑 `freshfish trigger delivery.verify`。hook 里经 `go run ./cmd/freshfish` 调用这些门禁。

## 许可

MIT，见 [LICENSE](LICENSE)。
