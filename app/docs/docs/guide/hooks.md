# 外部 hook 接入（可选）

AgentGuard 不安装、不托管 `.git/hooks`，也不实现自己的 hook 框架。这页只是可选参考：让 Agent 或使用者按自己使用的外部 hook 工具，调用 AgentGuard 已有的 `--staged` 门禁即可。

## 可用入口

- `agentguard docs --staged`：只读 `git diff --cached` 的 index 变更，检查 code 节点 `docs` 绑定是否同步。
- `agentguard tests --staged`：同一变更集，检查 code 节点 `tests` 绑定是否同步。
- `.agentguard/docs.lock.json` 作为生成物不计入 `--staged` 变更集，单独 `confirm` 不会触发门禁。
- `agentguard trigger delivery.verify`：完整交付门禁，适合 pre-push 或 CI。

退出码即 hook 判定：0 通过、1 阻断、2 用法或执行错误。

## Git 原生 hook

`.git/hooks/pre-commit`（自行创建，AgentGuard 不代管）：

```sh
#!/bin/sh
agentguard docs --staged || exit 1
agentguard tests --staged || exit 1
```

`.git/hooks/pre-push` 可以直接调 `agentguard trigger delivery.verify`。

## pre-commit 框架

`.pre-commit-config.yaml`：

```yaml
repos:
  - repo: local
    hooks:
      - id: agentguard-docs
        name: agentguard docs --staged
        entry: agentguard docs --staged
        language: system
        pass_filenames: false
      - id: agentguard-tests
        name: agentguard tests --staged
        entry: agentguard tests --staged
        language: system
        pass_filenames: false
```

其他 hook 管理器（lefthook、husky 等）同理：把对应的 `agentguard ... --staged` 命令配到 staged 阶段即可。CI 的配置见仓库的 `.github/workflows/build.yml`。
