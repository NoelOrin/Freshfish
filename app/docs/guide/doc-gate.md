# 文档复核门控

文档会腐化：改完代码后需要有人顺着对应关系核对文档。Freshfish 把「代码 ↔ 文档」绑定写进治理图（唯一来源），代码变更时输出确定性的复核清单，由 agent 判断文档要不要改。

## 用法

```sh
freshfish docs HEAD            # 本仓库自检：检查未提交变更
freshfish docs origin/release  # CI：以目标分支为 base
freshfish docs --auto          # push/CI：FRESHFISH_BASE → 上游 → baseRef
```

命令以 `git merge-base <base> HEAD` 为基准取变更集，再补未跟踪的新文件；`--staged` 只读 index；`--auto` 的实际基线写入报告的 `base` 字段。变更集按治理图的归属规则与绑定分类比对。对每个有非空 `docs` 绑定、且 `changedFiles`/`changedDocs`/`impactedBy` 任一非空的 code 节点，输出：

- `changedFiles`：该 code 直接归属（源码）的变更文件；
- `changedDocs`：被绑定为该 code 文档的变更文件；
- `impactedBy`：因 `dependsOn` 依赖传播而影响该 code 的源码变更种子（omitempty）；
- `docs`：需要核对的绑定文档路径；
- `docNodes`：覆盖这些文档的 doc 节点及其 `summary`、`owner`、`review`；
- `module`：对应模块的 `duty`、`boundary`，帮助判断是否影响文档。

agent 逐项阅读并判断是否需要更新文档：需要就改，不需要就保持原样。复核完成后按 code 运行 `freshfish confirm <code>...`（可一次多个，自动去重排序；参数必须是 code 节点）写入确认记录，门控才放行（退出 `0`）；未确认时退出 `1`。CLI 不计算腐化程度，也不要求绑定文档必须进入变更集。

`tests` 门禁与 `docs` 同一套契约：对应代码变更时提醒复核 `tests` 绑定的测试，不要求测试文件进入变更集，未确认退出 `1`，`confirm <code>...` 后退出 `0`。确认摘要覆盖该 code 的归属文件、`dependsOn` 传递闭包内 code 的归属文件，以及它自己的绑定文档与测试。

`docs` 与 `tests` 共用 `cmd/freshfish/sync.go` 的变更集与分类：文件先按 docs 绑定、再按 tests 绑定分类，最后才是路径归属；**没有 `*_test.go` 特判**——被归属但未绑定的测试文件计入 `changedFiles`（直接源码变更）。绑定文档/测试的变更不沿依赖传播，只有 `changedFiles` 种子会经 `dependsOn` 反向边传播为下游的 `impactedBy`。确认记录 `.freshfish/confirmations/<code>.json` 在 merge-base 与 `--staged` 两条变更集路径中都被排除，确认动作本身不会让门禁漂移。`freshfish verify` 只读校验所有绑定了 docs/tests 的 code：记录缺失或摘要变化退出 `1`，记录损坏（非 JSON、未知字段、`version != 1`、digest 非法）退出 `2`。

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 对应代码变更均已确认复核。 |
| `1` | 有代码节点尚未确认复核；stdout 是 JSON，stderr 输出对应文档、owner/review 与模块职责提醒。`verify` 另有缺失/摘要不符的退出 1。 |
| `2` | 用法错误（含 `confirm` 无参数或参数不是 code）、`--auto` 无法解析基线、索引读取失败、确认记录损坏或 git 执行失败。 |

stdout 形如 `{"base":"HEAD","changed":3,"reviews":[{"code":"code.docs","changedFiles":["..."],"changedDocs":["README.md"],"docs":["README.md"],"docNodes":[...],"module":{...},"confirmed":false}]}`（`impactedBy` 无值时省略）；stderr 每个未确认的 code 输出提醒与 `freshfish confirm <code>` 提示。

## 声明绑定

`docs` 字段只属于 `code` 节点，列出该范围覆盖的文档路径；绑定路径按精确文件匹配（不做目录通配），而 `paths` 归属支持目录前缀与 glob。实际声明见 [`code.docs.json`](https://github.com/NoelOrin/Freshfish/blob/release/.freshfish/nodes/code.docs.json) 与 [`code.docs-site.json`](https://github.com/NoelOrin/Freshfish/blob/release/.freshfish/nodes/code.docs-site.json)。改代码时由当前 Agent 按 `docs` 输出的清单核对对应文档，交付前再自查一次。每个 code 节点必须显式包含 `docs` 与 `tests` 两个键，没有绑定时写空数组。

## 相关门禁与延伸阅读

测试复核门禁（`tests`）、引用门禁（`refs`）、按 code 的确认记录（`confirm` / `verify`）与 Git 协同共用同一套变更集、分类与摘要契约，完整命令语义见[命令参考](/guide/commands) 与 [README](https://github.com/NoelOrin/Freshfish/blob/release/README.md)。`refs` 会列出未绑定到任何 `code.docs` 的 Markdown 文档（`unbound`），新文档由 agent 决定归属与绑定策略；外部 hook 用法见[外部 hook 接入](/guide/hooks)。
