# 接入下游仓库

给外部 Agent 使用的技能在 [skills/agentguard/SKILL.md](https://github.com/NoelOrin/agentguard/blob/release/skills/agentguard/SKILL.md)，它检测 `.agentguard/`、按 `locate → show → trigger` 顺序工作并维护派生物。

## 1. 构建 CLI

在本仓库构建二进制并放进 PATH：

```sh
go build -o ~/bin/agentguard ./cmd/agentguard
```

## 2. 链入 Agent 技能目录

```sh
ln -s "$PWD/skills/agentguard" ~/.dsh/skills/agentguard
```

按实际运行时替换技能目录；链入后技能随会话激活。

## 3. 在目标仓库使用

从目标仓库根目录运行 `agentguard locate <path>` 开始定位。若目标仓库尚无 `.agentguard/`，不要在工作途中新建治理图，按常规方式工作。

## 分支与交付

分支流转规范见 [AGENTS.md](https://github.com/NoelOrin/agentguard/blob/release/AGENTS.md) 与 [README「分支管理」](https://github.com/NoelOrin/agentguard/blob/release/README.md#分支管理)：`feature/* → dev-MMDD → release`，`release` 是唯一主干且不直接提交。交付前运行 `agentguard trigger delivery.verify`，失败时修复并重跑，不绕过门禁、不代发。
