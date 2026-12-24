# 快速开始

AgentGuard 是一个独立 Go CLI（Go 1.24+）。治理定义随仓库放在 `.agentguard/`，不依赖外部服务。

**项目定位**：仓库治理门控 CLI，不是 agent，也不做腐化评分或文档内容检查。它按 `.agentguard/` 治理图定位归属、在代码变更时提醒 agent 复核对应文档，并要求 `confirm` 确认后才放行；不扫描源码或 AST，不安装或托管 Git hook。

## 安装

从源码构建二进制并放进 PATH：

```sh
go build -o ~/bin/agentguard ./cmd/agentguard
```

也可以不构建，直接用 `go run ./cmd/agentguard <命令>`；完整安装与接入说明见 [README.md](https://github.com/NoelOrin/agentguard/blob/release/README.md)。

## 从仓库根目录运行

```sh
agentguard locate internal/graph/workflow.go
agentguard show module.graph
agentguard events
agentguard graph delivery.verify
agentguard docs HEAD
```

固定顺序是 `locate → show → trigger`：先定位归属，再按需读取单个节点，交付前触发门禁。外部 Agent 的接入流程见 [skills/agentguard/SKILL.md](https://github.com/NoelOrin/agentguard/blob/release/skills/agentguard/SKILL.md)。

## 下一步

- [命令参考](/guide/commands) — 每个命令的用途与退出码。
- [四层治理模型](/guide/governance) — 节点类型与知识字段。
- [文档复核门控](/guide/doc-gate) — 代码变更如何提醒复核并确认放行。
