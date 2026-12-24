# 文档复核门控

文档会腐化：改完代码后需要有人顺着对应关系去核对文档。AgentGuard 把「代码 ↔ 文档」绑定写进治理图作为唯一来源，代码变更时输出确定性的复核清单，由 agent 判断文档要不要改。

## 用法

```sh
agentguard docs HEAD            # 本仓库自检：检查未提交变更
agentguard docs origin/main     # CI：以目标分支为 base
```

命令以 `git merge-base <base> HEAD` 为基准取变更集，再补上未跟踪的新文件；`--staged` 只读 index；变更集按治理图的归属规则比对。对每个有 `docs` 绑定的变更 code 节点，输出：

- `changedFiles`：该 code 节点覆盖的变更文件；
- `docs`：需要核对的绑定文档路径；
- `docNodes`：覆盖这些文档的 doc 节点及其 `summary`、`owner`、`review`；
- `module`：对应模块的 `duty`、`boundary`，帮助判断是否影响文档。

agent 收到提醒后逐项阅读并判断是否需要更新文档：需要就改，不需要就保持原样。复核完成后运行 `agentguard confirm` 确认当前状态，门控才放行（退出 `0`）；未确认时退出 `1`。CLI 不计算腐化程度，也不要求绑定文档必须进入变更集。`docs` 与 `tests` 共用 `sync.go` 的变更集与非源码分类：绑定文档、绑定测试与任意 `_test.go` 都不算源码变更；生成物 `.agentguard/docs.lock.json` 在 merge-base 与 `--staged` 两条路径都排除。

设计说明见 [doc-governance-design.md](https://github.com/NoelOrin/agentguard/blob/release/docs/superpowers/specs/2026-12-15-doc-governance-design.md)。

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 对应代码变更均已确认复核。 |
| `1` | 有代码节点尚未确认复核；stdout 是 JSON，stderr 输出对应文档、owner/review 与模块职责提醒。 |
| `2` | 用法错误、索引读取失败或 git 执行失败。 |

stdout 形如 `{"base":"HEAD","changed":3,"reviews":[{"code":"code.docs","docs":["README.md"],"docNodes":[...],"module":{...},"confirmed":false}]}`；stderr 每个未确认的 code 输出提醒与确认提示。

## 测试同步门禁

`agentguard tests <base|--staged>` 与 docs 共用变更集分类，但保留同步门禁：`tests` 字段只属于 code 节点，改代码而绑定测试文件不在同变更集就退出 `1`；只改测试或文档不误报。`refs` 校验测试路径存在，`lock` 摘要覆盖测试文件。

## 引用门禁

`agentguard refs` 检查文档指向的对象真实存在：`docs` 声明的每个文件必须存在，Markdown 中指向本仓库的链接必须可解析，无主路径会列出。退出码 `0` 通过、`1` 有问题、`2` 用法或执行错误。

## 确认记录

`agentguard confirm` 为每个有 docs 绑定的 code 节点写 `.agentguard/docs.lock.json`：`commit` 是确认时的 HEAD，`digest` 是 paths 与 docs 文件内容的 sha256。`agentguard lock` 重算摘要并比对，缺失或变化退出 `1`，一致退出 `0`。在 agent 顺着复核清单完成判断后手动运行 `confirm`。

## 声明绑定

`docs` 字段只属于 `code` 节点，列出该范围覆盖的文档路径，路径按精确匹配、不做目录通配。实际声明见 [`code.docs.json`](https://github.com/NoelOrin/agentguard/blob/release/.agentguard/nodes/code.docs.json) 与 [`code.docs-site.json`](https://github.com/NoelOrin/agentguard/blob/release/.agentguard/nodes/code.docs-site.json)。改代码时由当前 Agent 按 `docs HEAD` 输出的清单核对对应文档，交付前再自查一次。

## Git 协同

`agentguard docs --staged` / `agentguard tests --staged` 可直接被外部 hook 调用，见[外部 hook 接入](/guide/hooks)。AgentGuard 不安装、不托管 `.git/hooks`。
