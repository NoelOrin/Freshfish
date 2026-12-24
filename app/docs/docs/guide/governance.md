# 四层治理模型

AgentGuard 把仓库治理拆成四层：**业务编排 → 业务 → 模块 → 代码**。每个节点一个 JSON 文件放在 `.agentguard/nodes/`，结构字段描述连线与执行，知识字段描述这一层做事时必须知道的事。

节点结构与字段约束见 [README「节点知识」](https://github.com/NoelOrin/agentguard/blob/release/README.md#节点知识)，实际定义见 [`.agentguard/nodes/`](https://github.com/NoelOrin/agentguard/tree/release/.agentguard/nodes)。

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

上表由 `governance.data.ts` 在构建时从 `.agentguard/nodes` 生成，不手写；知识字段的含义见各层节点自身的字段。

## doc 节点

`doc` 是一等文档节点（不属于业务编排链）：`paths` 指向文档、`refs` 指回 code 节点，`owner` 说明谁负责、`review` 说明何时复核。`locate` 的返回中 `docs` 列出相关 doc 节点 ID。

`summary` 是压成一行的结论，供 `locate`、`graph`、`trigger` 展示；`body` 可选，放长尾知识（4096 字节内）。`check` 与 `show` 会拒绝缺知识字段的节点，不留兼容层。

## 派生物

`.agentguard/paths.json` 与 `*.mmd` 快照由 CLI 从同一份节点定义生成，不手改。路径或引用变化后用 `agentguard index` 重建索引，编排变化后用 `agentguard graph <event>` 刷新快照，再用 `agentguard check` 校验新鲜度。

## 验证与工具提示

`command` 是门禁实际执行的 argv 数组（不经 shell），`verify` 说明它判定什么；`tools` 只提示该范围还能用哪些外部验证命令，仅 `code` 节点可声明，最多 32 项。治理图不做测试实现，只判定结果。
