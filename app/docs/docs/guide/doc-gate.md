# 文档同步门禁

文档会腐化：改完代码后没有硬约束逼着人同步文档。AgentGuard 把「代码 ↔ 文档」绑定写进治理图作为唯一来源，并在交付门禁里检查。

## 用法

```sh
agentguard docs HEAD            # 本仓库自检：检查未提交变更
agentguard docs origin/main     # CI：以目标分支为 base
```

命令用 `git diff --name-only <base>` 取变更集，再补上未跟踪的新文件；变更集按治理图的归属规则比对。代码节点若有 `docs` 绑定，而绑定文档没有任何一个进入变更集，就记为一条违规。文档单独改动不误报。

设计说明见 [doc-governance-design.md](https://github.com/NoelOrin/agentguard/blob/release/docs/superpowers/specs/2026-12-15-doc-governance-design.md)。

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 绑定文档已同步。 |
| `1` | 有代码节点缺少文档更新；stdout 是 JSON，stderr 每个违规一行。 |
| `2` | 用法错误、索引读取失败或 git 执行失败。 |

stdout 形如 `{"base":"HEAD","changed":3,"violations":[{"code":"code.docs","docs":["README.md"]}]}`，供 CI 消费；门禁只判定文档文件是否改动，不检查内容是否写对。

## 引用门禁与时效

`agentguard refs` 检查文档指向的对象真实存在：`docs` 声明的每个文件必须存在，Markdown 中指向本仓库的链接必须可解析，无主路径会列出。退出码 `0` 通过、`1` 有问题、`2` 用法或执行错误。

`agentguard stale` 用 git 历史报告时效：绑定代码最后改动晚于绑定文档最后改动的 code 节点列入 `stale`，只报告不阻断（退出码 `0`，执行错误为 `2`）。

## 确认记录

`agentguard confirm` 为每个有 docs 绑定的 code 节点写 `.agentguard/docs.lock.json`：`commit` 是确认时的 HEAD，`digest` 是 paths 与 docs 文件内容的 sha256。`agentguard lock` 重算摘要并比对，缺失或变化退出 `1`，一致退出 `0`；只改过文档不再等于确认过。

## 声明绑定

`docs` 字段只属于 `code` 节点，列出该范围覆盖的文档路径，路径按精确匹配、不做目录通配。实际声明见 [`code.docs.json`](https://github.com/NoelOrin/agentguard/blob/release/.agentguard/nodes/code.docs.json) 与 [`code.docs-site.json`](https://github.com/NoelOrin/agentguard/blob/release/.agentguard/nodes/code.docs-site.json)。改代码时由当前 Agent 更新对应文档，交付前用 `docs HEAD` 自查。
