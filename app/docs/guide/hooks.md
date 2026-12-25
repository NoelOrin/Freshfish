# 外部 hook 接入（可选）

Freshfish 不安装、不托管 `.git/hooks`，也不实现自己的 hook 框架。这页只是可选参考：让 Agent 或使用者按自己使用的外部 hook 工具，调用 Freshfish 已有的 `--staged` 门禁即可。

## 可用入口

- `freshfish docs --staged`：只读 `git diff --cached` 的 index 变更，对应代码变更时提醒复核 code 节点 `docs` 绑定文档，未确认复核则阻断。
- `freshfish tests --staged`：同一变更集，检查 code 节点 `tests` 绑定是否同步。
- `.freshfish/docs.lock.json` 作为生成物不计入 `--staged` 变更集，单独 `confirm` 不会触发门禁。
- `freshfish trigger delivery.verify`：完整交付门禁，适合 pre-push 或 CI。

退出码即 hook 判定：0 通过、1 阻断、2 用法或执行错误。

## Git 原生 hook

`.git/hooks/pre-commit`（自行创建，Freshfish 不代管）：

```sh
#!/bin/sh
freshfish docs --staged || exit 1
freshfish tests --staged || exit 1
```

`.git/hooks/pre-push` 可以直接调 `freshfish trigger delivery.verify`。

## pre-commit 框架

`.pre-commit-config.yaml`：

```yaml
repos:
  - repo: local
    hooks:
      - id: freshfish-docs
        name: freshfish docs --staged
        entry: freshfish docs --staged
        language: system
        pass_filenames: false
      - id: freshfish-tests
        name: freshfish tests --staged
        entry: freshfish tests --staged
        language: system
        pass_filenames: false
```

其他 hook 管理器（如 lefthook、husky）同理：把对应的 `freshfish ... --staged` 命令配到 staged 阶段即可。本仓库自己的 lefthook 配置见下节。CI 的配置见仓库的 `.github/workflows/build.yml`。

## 本仓库的 lefthook 配置

本仓库使用 [lefthook](https://lefthook.dev/) 管理本地 hook，配置在 `lefthook.yml`：

- `pre-commit`：`go run ./cmd/freshfish docs --staged`、`go run ./cmd/freshfish tests --staged`
- `pre-push`：`go run ./cmd/freshfish trigger delivery.verify`

克隆后运行 `lefthook install` 安装（仓库的 `npm install` 也会通过 `prepare` 脚本执行）。`lefthook.yml` 只是本仓库的开发配置，不随 Freshfish npm 包分发；Freshfish CLI 本身仍不安装或托管 hook。
