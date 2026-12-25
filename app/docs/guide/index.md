# 快速开始

Freshfish 是一个独立 Go CLI（Go 1.24+）。治理定义随仓库放在 `.freshfish/`，不依赖外部服务。

**项目定位**：仓库治理门控 CLI，不是 agent，也不做腐化评分或文档内容检查。它按 `.freshfish/` 治理图定位归属、在代码变更时提醒 agent 复核对应文档（报告含 `changedFiles`/`changedDocs`/`changedTests`/`impactedBy`），并要求按 code `confirm` 确认后才放行；不扫描源码或 AST，不安装或托管 Git hook。

## 安装

安装预编译的 npm 包（支持 Linux、macOS、Windows 的 amd64 与 arm64）：

```sh
npm install -g freshfish
freshfish --help
```

或从源码构建二进制并放进 PATH：

```sh
go build -o ~/bin/freshfish ./cmd/freshfish
```

也可以不构建，直接用 `go run ./cmd/freshfish <命令>`；完整安装与接入说明见 [README.md](https://github.com/NoelOrin/Freshfish/blob/release/README.md)。

## 从仓库根目录运行

```sh
freshfish locate internal/graph/workflow.go
freshfish show module.graph
freshfish events
freshfish graph delivery.verify
freshfish docs --auto
freshfish confirm code.graph code.docs
freshfish verify
```

固定顺序是 `locate → show → trigger`：先定位归属，再按需读取单个节点，交付前触发门禁。外部 Agent 的接入流程见 [skills/freshfish/SKILL.md](https://github.com/NoelOrin/Freshfish/blob/release/skills/freshfish/SKILL.md)。

## 下一步

- [命令参考](/guide/commands) — 每个命令的用途与退出码。
- [四层治理模型](/guide/governance) — 节点类型与知识字段。
- [文档复核门控](/guide/doc-gate) — 代码变更如何提醒复核并确认放行。
