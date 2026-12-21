---
layout: home

hero:
  name: AgentGuard
  text: 仓库治理图 CLI
  tagline: 定位归属 · 校验门禁 · 同步文档
  actions:
    - theme: brand
      text: 快速开始
      link: /guide/
    - theme: alt
      text: GitHub
      link: https://github.com/NoelOrin/agentguard

features:
  - icon: 🧭
    title: 从路径定位归属
    details: 输入仓库相对路径，返回代码节点、模块与引用它的业务 ID，不扫描源码或 AST。
  - icon: 🧱
    title: 四层治理模型
    details: 业务编排 → 业务 → 模块 → 代码，定义随仓库存放于 .agentguard/，可按需下钻。
  - icon: ✅
    title: 交付门禁与文档同步
    details: trigger 按编排执行命令；docs 比对代码变更与绑定文档，未同步即阻断交付。
---
