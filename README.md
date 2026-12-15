# AgentGuard

AgentGuard 是一个独立 Go CLI（Go 1.24+）。它把仓库治理拆成四层：**业务编排 → 业务 → 模块 → 代码**。同一个编排定义既能触发执行，也能导出局部流图。不扫描源码或 AST。

## 从路径或事件进入

从仓库根目录运行：

```sh
go run ./cmd/agentguard locate internal/graph/workflow.go
go run ./cmd/agentguard show module.graph
go run ./cmd/agentguard events
go run ./cmd/agentguard graph delivery.verify
go run ./cmd/agentguard docs HEAD
```

`locate` 只读路径索引：精确文件优先，其次是最深的目录前缀；新文件也能定位。返回代码、模块和引用该模块的业务 ID。`show` 每次只读一个节点，按需用返回的引用继续下钻；`graph` 只导出指定事件对应的编排，不展开业务、模块或源码。未命中不会回退到全图扫描。

## 文档同步门禁

code 节点用 `docs` 声明该范围覆盖的文档路径。代码改了而绑定文档没跟着改，门禁阻断：

```sh
go run ./cmd/agentguard docs HEAD
```

命令把 `git diff --name-only <base>` 的结果与未跟踪的新文件合并成变更集，按 `locate` 的归属规则比对。退出码 `0` 表示绑定文档已同步、`1` 表示有代码节点缺少文档更新、`2` 表示用法或 git 错误。只判定文档文件是否改动，不检查内容是否写对。CI 把 `HEAD` 换成目标分支（例如 `origin/main`）。

stdout 是给 CI 消费的 JSON：`{"base":"HEAD","changed":3,"violations":[{"code":"code.docs","docs":["README.md"]}]}`；stderr 每个违规 code 一行。

## 外部 Agent 接入

[skills/agentguard](skills/agentguard/SKILL.md) 是给外部 Agent 的技能：检测 `.agentguard/`、按 `locate → show → trigger` 的顺序工作、维护派生物。把它链进运行时的技能目录即可随会话激活：

```sh
ln -s "$PWD/skills/agentguard" ~/.dsh/skills/agentguard   # 按实际运行时替换目录
```

下游仓库接入时，先在本仓库构建二进制并放进 PATH，再从目标仓库根目录运行：

```sh
go build -o ~/bin/agentguard ./cmd/agentguard
```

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
| `code` | `paths` `command` `tools` `docs` | `entry` 从哪读起 · `verify` 该 command 在判定什么 |

`summary` 是压成一行的结论，供 `locate`、`graph`、`trigger` 展示；知识字段是展开的判据，两者不重复同一件事。`body` 可选，放长尾知识，4096 字节内。以 `/` 结尾的路径表示目录。

## 验证与工具提示

验证分两处表达：`command` 是门禁实际执行的命令，`verify` 说明它判定什么。`tools` 只提示该范围还能用哪些外部验证工具——写通用命令行，不绑定具体执行者。治理图不做测试实现，只判定结果并给出工具线索，真正的验证由外部工具完成。

`tools` 仅 `code` 节点可声明，最多 32 项，每项非空且不超过 128 字节；其他层声明会被拒绝。

## 触发交付验证

```sh
go run ./cmd/agentguard trigger delivery.verify
```

本仓库的交付编排依次走 `validate → docs → test`：先检查图定义与索引，再检查文档同步，最后运行 Go 测试；触发器只解析实际执行到的业务分支。Git hook 或 CI 可以调用同一入口，本工具不自动安装 hook，也不代发。`trigger` 会执行仓库声明的命令，只对可信仓库运行；无需 shell。使用构建后的二进制时，退出码 `0` 表示成功、`1` 表示流程阻断或路径未命中、`2` 表示用法或配置/执行错误。

## 分支管理

三个层级，生命周期从长到短。`release` 是唯一固定主干分支，没有 `main`：

| 分支 | 命名 | 生命周期 | 职责 |
|---|---|---|---|
| `release` | 固定 | 长期 | 始终可发布的唯一主干；只接 `dev-MMDD` 与小改动 `feature/*` 的合并，不直接提交 |
| `dev-MMDD` | `dev-1215` | 中短期（一到数周） | 该阶段的集成分支，承载多个 `feature/*`；阶段结束合并回 `release` 并删除 |
| `feature/*` | `feature/docs-gate` | 短命（一两个工作日） | 从 `dev-MMDD` 或 `release` 切出，单一改动，合并后即删 |

流向：`feature/* → dev-MMDD → release → tag v* → Release`。小改动 `feature/*` 可直接合 `release`。`release` 是默认分支且受保护；`dev-MMDD` 与 `feature/*` 按需创建，用完删除。
