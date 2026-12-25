---
layout: home

hero:
  name: Freshfish
  text: 仓库治理门控 CLI
  tagline: 定位归属 · 提醒复核 · 交付门控
  image:
    src: /freshfish-logo.svg
    alt: Freshfish
  actions:
    - theme: brand
      text: 快速开始
      link: /guide/
    - theme: alt
      text: GitHub
      link: https://github.com/NoelOrin/Freshfish

features:
  - icon: 🧭
    title: 从路径定位归属
    details: 输入仓库相对路径，返回代码节点、模块与引用它的业务 ID，不扫描源码或 AST。
  - icon: 🧱
    title: 四层治理模型
    details: 业务编排 → 业务 → 模块 → 代码，定义随仓库存放于 .freshfish/，可按需下钻。
  - icon: ✅
    title: 交付门控与文档复核提醒
    details: trigger 按编排执行命令；docs 在对应代码变更时提醒 agent 复核绑定文档，确认后才放行。
---
