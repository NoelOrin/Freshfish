# 文档复核门控

文档会腐化：改完代码后需要有人顺着对应关系核对文档。Freshfish 把「代码 ↔ 文档」绑定写进治理图（唯一来源），代码变更时输出确定性的复核清单，由 agent 判断文档要不要改。

## 用法

```sh
freshfish docs HEAD            # 本仓库自检：检查未提交变更
freshfish docs origin/release  # CI：以目标分支为 base
```

命令以 `git merge-base <base> HEAD` 为基准取变更集，再补未跟踪的新文件；`--staged` 只读 index；变更集按治理图的归属规则比对。对每个有 `docs` 绑定的变更 code 节点，输出：

- `changedFiles`：该 code 节点覆盖的变更文件；
- `docs`：需要核对的绑定文档路径；
- `docNodes`：覆盖这些文档的 doc 节点及其 `summary`、`owner`、`review`；
- `module`：对应模块的 `duty`、`boundary`，帮助判断是否影响文档。

agent 逐项阅读并判断是否需要更新文档：需要就改，不需要就保持原样。复核完成后运行 `freshfish confirm` 确认当前状态，门控才放行（退出 `0`）；未确认时退出 `1`。CLI 不计算腐化程度，也不要求绑定文档必须进入变更集。

`docs` 与 `tests` 共用 `cmd/freshfish/sync.go` 的变更集与非源码分类：绑定文档、绑定测试与任意 `_test.go` 都不算源码变更；生成物 `.freshfish/docs.lock.json` 在 merge-base 与 `--staged` 两条路径都排除。

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 对应代码变更均已确认复核。 |
| `1` | 有代码节点尚未确认复核；stdout 是 JSON，stderr 输出对应文档、owner/review 与模块职责提醒。 |
| `2` | 用法错误、索引读取失败或 git 执行失败。 |

stdout 形如 `{"base":"HEAD","changed":3,"reviews":[{"code":"code.docs","docs":["README.md"],"docNodes":[...],"module":{...},"confirmed":false}]}`；stderr 每个未确认的 code 输出提醒与确认提示。

## 声明绑定

`docs` 字段只属于 `code` 节点，列出该范围覆盖的文档路径，路径按精确匹配、不做目录通配。实际声明见 [`code.docs.json`](https://github.com/NoelOrin/Freshfish/blob/release/.freshfish/nodes/code.docs.json) 与 [`code.docs-site.json`](https://github.com/NoelOrin/Freshfish/blob/release/.freshfish/nodes/code.docs-site.json)。改代码时由当前 Agent 按 `docs HEAD` 输出的清单核对对应文档，交付前再自查一次。

## 相关门禁与延伸阅读

测试同步门禁（`tests`）、引用门禁（`refs`）、确认记录（`confirm` / `lock`）与 Git 协同共用同一套变更集与确认契约，完整语义见 [README「文档复核门控」](https://github.com/NoelOrin/Freshfish/blob/release/README.md#文档复核门控)、[测试同步门禁](https://github.com/NoelOrin/Freshfish/blob/release/README.md#测试同步门禁)、[文档引用门禁](https://github.com/NoelOrin/Freshfish/blob/release/README.md#文档引用门禁)与[文档确认记录](https://github.com/NoelOrin/Freshfish/blob/release/README.md#文档确认记录)；外部 hook 用法见[外部 hook 接入](/guide/hooks)。
