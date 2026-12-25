# 四层治理模型

Freshfish 把仓库治理拆成四层：**业务编排 → 业务 → 模块 → 代码**。每个节点一个 JSON 文件放在 `.freshfish/nodes/`，结构字段描述连线与执行，知识字段描述这一层做事时必须知道的事。模块与代码是 **1:N**：一个 `module.refs` 可列 1–128 个 code，每个 code 恰好属于一个模块；工作流每个步骤显式声明要执行的 `code`（必须是该步骤业务所属模块拥有、且声明了非空 `command` 的 code），不再隐式取模块的第一个 code。

节点结构与字段约束见 [README「节点知识」](https://github.com/NoelOrin/Freshfish/blob/release/README.md#节点知识)，实际定义见 [`.freshfish/nodes/`](https://github.com/NoelOrin/Freshfish/tree/release/.freshfish/nodes)。

<script setup>
import { data as layers } from './governance.data'
</script>

<table>
  <thead>
    <tr><th>层</th><th>节点</th><th>知识字段（必填）</th></tr>
  </thead>
  <tbody>
    <tr v-for="layer in layers" :key="layer.kind">
      <td><code>{{ layer.kind }}</code></td>
      <td>{{ layer.count }} 个：{{ layer.nodes.join('、') }}</td>
      <td><code v-for="f in layer.fields" :key="f">{{ f }}</code></td>
    </tr>
  </tbody>
</table>

上表由 `governance.data.ts` 在构建时从 `.freshfish/nodes` 生成，不手写；知识字段的含义见各层节点自身的字段。

## doc 节点

`doc` 是一等文档节点（不属于业务编排链）：`paths` 指向文档、`refs` 指回 code 节点，`owner` 说明谁负责、`review` 说明何时复核。`locate` 的返回中 `docs` 列出相关 doc 节点 ID。

`summary` 是压成一行的结论，供 `locate`、`graph`、`trigger` 展示；`body` 可选，放长尾知识（16384 字节内）。`check` 与 `show` 会拒绝缺知识字段的节点，不留兼容层。

## 派生物

`.freshfish/paths.json` 与 `*.mmd` 快照由 CLI 从同一份节点定义生成，不手改。路径或引用变化后用 `freshfish index` 重建索引，编排变化后用 `freshfish graph <event>` 刷新快照，再用 `freshfish check` 校验新鲜度。

## 结构字段、上限与配置

- `code.paths` 支持字面文件、以 `/` 结尾的目录前缀与 glob（`*`、`?`、`**`、`**/`）；优先级为精确文件 > 最长目录前缀 > glob（字面字符多者优先，再比 pattern 长度与字典序）。`code` 必须**显式包含 `docs` 与 `tests` 两个键**，没有绑定时写空数组；`paths` 至少一项。
- `code.dependsOn` 声明依赖（B 依赖 A），用于变更传播与确认摘要闭包；可选 `dir`（仓库相对工作目录）与 `timeout`（正的 Go duration，如 `"2m"`）。`command` 是门禁实际执行的 argv 数组（不经 shell，`argv[0]` 为裸命令名），`verify` 说明它判定什么；被工作流步骤引用的 code 必须声明 `command`。`tools` 只提示该范围还能用哪些外部验证命令，仅 `code` 节点可声明，最多 64 项、每项 ≤256 字节。治理图不做测试实现，只判定结果。
- 条目上限：`refs`/`steps`/`paths`/`docs`/`tests`/`dependsOn`/`command` 各 128；`summary` ≤2048B，知识字段（`trigger`/`gate`/`goal`/`accept`/`duty`/`boundary`/`entry`/`verify`/`owner`/`review`）≤4096B，`body` ≤16384B；节点文件与 `.freshfish/config.json` 各 ≤65536B。
- `.freshfish/config.json` 可选且严格解码：`ignore`（≤128 个 glob，只收窄 `refs` 的 `unowned`/`unbound`/链接扫描）、`docsSiteRoot`（站点根链接 `/x` 的解析前缀，如 `app/docs`，无扩展名补 `.md`）、`baseRef`（`docs/tests --auto` 的最终回退基线）。未知字段（例如 `allow`）会被拒绝；仓库配置不能授权 trigger 命令。
- 确认记录为 `.freshfish/confirmations/<code>.json`（`version`/`commit`/`confirmedAt`/`digest`），由 `freshfish confirm <code>...` 按 code 原子写入；`freshfish verify` 只读校验。确认按 code 局部进行，不设全局快照，也不接受无参 `confirm`。
