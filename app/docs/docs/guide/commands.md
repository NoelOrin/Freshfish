# 命令参考

所有命令在仓库根目录执行；定义与索引都相对当前目录。完整说明见 [README.md](https://github.com/NoelOrin/agentguard/blob/release/README.md)。

| 命令 | 用途 |
| --- | --- |
| `agentguard locate <path>` | 按路径索引定位代码、模块与业务 ID；精确文件优先，其次最深目录前缀。 |
| `agentguard show <node-id>` | 一次只读一个节点，按 `refs` 下钻；不整读节点目录。 |
| `agentguard events` | 列出事件 → 业务编排的映射。 |
| `agentguard graph <event>` | 导出指定事件的编排 Mermaid 快照，不展开业务/模块/源码。 |
| `agentguard docs <base>` | 比对代码变更与 code 节点 `docs` 绑定；`base` 如 `HEAD`、`origin/release`。 |
| `agentguard refs` | 文档引用门禁：docs 声明路径存在、Markdown 链接可解析、列出无主路径。 |
| `agentguard stale` | 时效报告：列出绑定代码最后改动晚于文档的节点，只报告不阻断。 |
| `agentguard confirm` | 确认文档后写 `.agentguard/docs.lock.json` 的 commit + 摘要确认记录。 |
| `agentguard lock` | 校验确认记录与当前状态；缺失或摘要变化退出 `1`。 |
| `agentguard check` | 全图校验：类型、断链、路径归属冲突、缺知识字段、索引过期。 |
| `agentguard index` | 从节点声明生成 `.agentguard/paths.json`（派生物，不手改）。 |
| `agentguard trigger <event>` | 执行编排声明的命令并按退出码判定通过 / 阻断。 |

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 成功；触发流程到达通过终态。 |
| `1` | 路径未命中、文档未同步；触发流程阻断。 |
| `2` | 用法错误、图定义非法、索引过期或命令执行失败。 |

`trigger` 只执行仓库声明的命令，不经 shell，只对可信仓库运行；本工具不自动安装 hook，也不代发。
