# 命令参考

所有命令在仓库根目录执行；定义与索引都相对当前目录。完整说明见 [README.md](https://github.com/NoelOrin/Freshfish/blob/release/README.md)。

`freshfish help` 打印全部命令的内置英文帮助，`freshfish help <command>` 打印单个命令；`freshfish -h` / `--help` 与 `freshfish <command> -h` / `--help` 等价。帮助不读取治理图。

| 命令 | 用途 |
| --- | --- |
| `freshfish help [command]` | 内置英文帮助：全部命令或单个命令的用法、说明与退出码。 |
| `freshfish locate <path>` | 按路径索引定位代码、模块与业务 ID；优先级为精确文件 > 最长目录前缀 > glob。 |
| `freshfish locate-many <path>...` | 一次解析多个路径，返回以路径为键的对象，未命中为 `null`。 |
| `freshfish show <node-id>` | 一次只读一个节点，按 `refs` 下钻；不整读节点目录。 |
| `freshfish events` | 列出事件 → 业务编排的映射。 |
| `freshfish graph <event>` | 导出指定事件的编排 Mermaid 快照，不展开业务/模块/源码。 |
| `freshfish docs <base\|--staged\|--auto>` | 文档复核门控：对应代码变更且未确认复核时提醒对应文档并退出 `1`，`confirm <code>...` 后放行；`base` 如 `HEAD`、`origin/release`，`--staged` 只读 index，`--auto` 按 `FRESHFISH_BASE` → 上游 → `config.baseRef` 解析基线。 |
| `freshfish tests <base\|--staged\|--auto>` | 测试复核门禁：对应代码变更且未确认复核时提醒 `tests` 绑定的测试并退出 `1`，`confirm <code>...` 后放行；不要求测试文件进入变更集。 |
| `freshfish refs` | 文档引用门禁：docs/tests 声明路径存在、Markdown 链接可解析（跳过代码围栏与行内代码，站点根链接按 `docsSiteRoot` 解析）、列出无主路径（`unowned`）与未绑定到任何 `code.docs` 的 Markdown 文档（`unbound`）；`ignore` 只收窄该扫描。 |
| `freshfish confirm <code>...` | 按点名的 code 计算摘要（归属文件 + `dependsOn` 闭包 + 自身 docs/tests 绑定），原子写 `.freshfish/confirmations/<code>.json`；至少一个参数，参数必须是 code 节点。 |
| `freshfish verify` | 只读校验所有绑定了 docs 或 tests 的 code：记录缺失或摘要变化退出 `1`，记录损坏退出 `2`；不写文件。 |
| `freshfish check` | 全图校验：类型、断链、路径归属冲突、缺知识字段、缺 `docs`/`tests` 键、索引过期。 |
| `freshfish index` | 从节点声明生成 `.freshfish/paths.json`（派生物，不手改）。 |
| `freshfish trigger <event>` | 执行编排声明的命令并按退出码判定通过 / 阻断；allowlist 来自内置集合、用户配置与 `FRESHFISH_ALLOW`，不经 shell，支持 `dir`/`timeout`。 |

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 成功；触发流程到达通过终态。 |
| `1` | 路径未命中、文档/测试复核未确认、文档引用门禁有缺失、`verify` 记录缺失/摘要不符，或触发流程阻断（含步骤超时）。 |
| `2` | 用法错误（含 `confirm` 无参数或参数不是 code）、图定义非法、索引过期、`--auto` 无法解析基线、确认记录损坏、命令执行失败或未授权。 |

`trigger` 只执行仓库外授权 allowlist 内的命令（内置 `go`/`true`/`false`、用户配置 `freshfish/config.json` 的 `allow`、`FRESHFISH_ALLOW` 环境变量的并集），不经 shell；仓库配置不能扩大授权。Freshfish 不安装或托管 hook，外部 hook 接入见[外部 hook 接入](/guide/hooks)（可选）。

Git 变更集从 `git merge-base <base> HEAD` 起算（另加未跟踪文件），`--staged` 只读 index，`--auto` 依次解析 `FRESHFISH_BASE`（空白视为未设置）、当前分支上游 `@{upstream}`、`.freshfish/config.json` 的 `baseRef`。

所有 git 调用经 `gitContext` 固定工作树与 git 目录并隔离仓库配置；`.freshfish/confirmations/` 下的确认记录在 merge-base 与 `--staged` 两条变更集路径中都被排除（`gitFiles` 全量文件集不过滤，摘要计算时再跳过）；纯图命令不依赖 git。
