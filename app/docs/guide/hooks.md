# 外部 hook 接入（可选）

Freshfish 不安装、不托管 `.git/hooks`，也不实现自己的 hook 框架。接入方式统一为：**外部 hook 触发 CLI 做检测，CLI 输出提醒并阻断，具体处理策略交给 Agent**（复核文档/测试后 `confirm`，为新文档补归属与绑定后重建索引）。

## 可用入口

- `freshfish docs --staged`：只读 `git diff --cached` 的 index 变更，对应代码变更时提醒复核 code 节点 `docs` 绑定文档，未确认复核则阻断。
- `freshfish tests --staged`：同一变更集，提醒复核 code 节点 `tests` 绑定的测试；不要求测试文件改动，未确认复核则阻断。
- `freshfish refs`：检测 docs/tests 声明缺失、断链、无主路径（`unowned`）与未绑定到任何 `code.docs` 的 Markdown 文档（`unbound`）；扫描时跳过代码块与行内代码，`ignore`/`docsSiteRoot` 来自 `.freshfish/config.json`。
- `.freshfish/confirmations/<code>.json` 是 `confirm <code>...` 写入的按 code 记录，不计入 `--staged` 变更集；确认动作本身不会触发门禁。`freshfish verify` 只读校验这些记录。
- `freshfish trigger delivery.verify`：完整交付门禁（validate → docs `--auto` → tests `--auto` → refs → verify → test），适合 pre-push 或 CI。

退出码即 hook 判定：0 通过、1 阻断（含 `verify` 缺失/摘要不符与步骤超时）、2 用法或执行错误（含 `confirm` 参数非法、记录损坏、`--auto` 无基线、未授权命令）。

## Git 原生 hook

`.git/hooks/pre-commit`（自行创建，Freshfish 不代管）：

```sh
#!/bin/sh
freshfish docs --staged || exit 1
freshfish tests --staged || exit 1
freshfish refs || exit 1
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
      - id: freshfish-refs
        name: freshfish refs
        entry: freshfish refs
        language: system
        pass_filenames: false
```

其他 hook 管理器（如 lefthook、husky）同理：把对应的 `freshfish ... --staged` 命令配到 staged 阶段即可。本仓库自己的 lefthook 配置见下节。CI 的配置见仓库的 `.github/workflows/build.yml`。

## 本仓库的 lefthook 配置

本仓库使用 [lefthook](https://lefthook.dev/) 管理本地 hook，配置在 `lefthook.yml`：

- `pre-commit`：`go run ./cmd/freshfish docs --staged`、`go run ./cmd/freshfish tests --staged`、`go run ./cmd/freshfish refs`
- `pre-push`：`go run ./cmd/freshfish trigger delivery.verify`

hook 只负责触发 CLI 检测并阻断，不决定策略；Agent 根据 CLI 输出复核并运行 `freshfish confirm <code>...`（或接入新文档）。`pre-push` 的 `trigger delivery.verify` 内 docs/tests 步使用 `--auto`：本地可经当前分支上游或 `.freshfish/config.json` 的 `baseRef` 解析基线；CI push/tag 由 workflow 导出 `FRESHFISH_BASE`（`github.event.before` 非空且非 40 个 0 时），全零或为空时不导出，回退到 `--auto` 其余来源。PR 的 docs/tests 门禁仍由 CI 显式传入 `BASE_SHA`。

克隆后运行 `lefthook install` 安装（仓库的 `npm install` 也会通过 `prepare` 脚本执行）。`lefthook.yml` 只是本仓库的开发配置，不随 Freshfish npm 包分发；Freshfish CLI 本身仍不安装或托管 hook。
