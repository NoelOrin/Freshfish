# 命令参考

所有命令在仓库根目录执行；定义与索引都相对当前目录。完整说明见 [README.md](https://github.com/NoelOrin/Freshfish/blob/release/README.md)。

`freshfish help` 打印全部命令的内置英文帮助，`freshfish help <command>` 打印单个命令；`freshfish -h` / `--help` 与 `freshfish <command> -h` / `--help` 等价。帮助不读取治理图。

| 命令 | 用途 |
| --- | --- |
| `freshfish help [command]` | 内置英文帮助：全部命令或单个命令的用法、说明与退出码。 |
| `freshfish locate <path>` | 按路径索引定位代码、模块与业务 ID；精确文件优先，其次最深目录前缀。 |
| `freshfish locate-many <path>...` | 一次解析多个路径，返回以路径为键的对象，未命中为 `null`。 |
| `freshfish show <node-id>` | 一次只读一个节点，按 `refs` 下钻；不整读节点目录。 |
| `freshfish events` | 列出事件 → 业务编排的映射。 |
| `freshfish graph <event>` | 导出指定事件的编排 Mermaid 快照，不展开业务/模块/源码。 |
| `freshfish docs <base|--staged>` | 文档复核门控：对应代码变更且未确认复核时提醒对应文档并退出 `1`，`confirm` 后放行；`base` 如 `HEAD`、`origin/release`，`--staged` 只读 index。 |
| `freshfish tests <base|--staged>` | 测试同步门禁：改代码须同步 code 节点 `tests` 声明的测试文件。 |
| `freshfish refs` | 文档引用门禁：docs 声明路径存在、Markdown 链接可解析、列出无主路径。 |
| `freshfish confirm` | 确认文档后写 `.freshfish/docs.lock.json` 的 commit + 摘要确认记录。 |
| `freshfish lock` | 校验确认记录与当前状态；缺失或摘要变化退出 `1`。 |
| `freshfish check` | 全图校验：类型、断链、路径归属冲突、缺知识字段、索引过期。 |
| `freshfish index` | 从节点声明生成 `.freshfish/paths.json`（派生物，不手改）。 |
| `freshfish trigger <event>` | 执行编排声明的命令并按退出码判定通过 / 阻断。 |

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 成功；触发流程到达通过终态。 |
| `1` | 路径未命中、文档复核未确认、文档引用门禁有缺失或确认记录不符；触发流程阻断。 |
| `2` | 用法错误、图定义非法、索引过期或命令执行失败。 |

`trigger` 只执行仓库声明的命令，不经 shell，只对可信仓库运行。Freshfish 不安装或托管 hook，外部 hook 接入见[外部 hook 接入](/guide/hooks)（可选）。

Git 变更集从 `git merge-base <base> HEAD` 起算（另加未跟踪文件），`--staged` 只读 index。

所有 git 调用经 `gitContext` 固定工作树与 git 目录并隔离仓库配置，`.freshfish/docs.lock.json` 在两条变更集路径中都被排除；纯图命令不依赖 git。
