# Freshfish

先用 `go run ./cmd/freshfish locate <仓库相对路径>` 定位代码和模块；需要一次定位多个路径时用 `go run ./cmd/freshfish locate-many <path>...`（返回以路径为键的对象，未命中为 `null`），避免逐条重复解析索引。再用 `go run ./cmd/freshfish show <节点ID>` 只看当前所需节点。若已知事件，使用 `events` 找到编排入口。不要一次加载整个节点目录。

需要命令清单、退出码或参数说明时，运行 `go run ./cmd/freshfish help`；单个命令用 `go run ./cmd/freshfish help <command>` 查看内置英文帮助。

本仓库用 lefthook 挂了本地 Git hook（配置见 `lefthook.yml`，克隆后 `lefthook install`，或 `npm install` 经 `prepare` 安装）：pre-commit 跑 `go run ./cmd/freshfish docs --staged` 与 `tests --staged`，pre-push 跑 `trigger delivery.verify`。门禁失败要修好再提交或推送，不绕过。

代码变更后门控会提醒复核文档（`go run ./cmd/freshfish docs HEAD`，提交前可用 `--staged`）：顺着输出 `reviews` 里的 `docs` 绑定文档、`docNodes` 的 `owner`/`review` 与 `module` 的 `duty`/`boundary`，逐个判断对应文档是否需要更新，需要就改、不需要就保持原样，并给出判断结论。复核完成后运行 `go run ./cmd/freshfish confirm` 确认当前状态，门控才放行；CLI 不计算腐化程度，也不要求必须改文档文件。

分支按 `feature/* → dev-MMDD → release` 流转，规范见 README「分支管理」；`release` 是唯一主干且不直接提交，短命 `feature` 合并后即删。

修改模块职责时，由当前 Agent 更新对应模块节点的 `duty`、`boundary` 并同步 `summary`。移动实现或变更归属时，更新对应代码节点的 `paths` 并按 README 重建索引。交付前运行 `go run ./cmd/freshfish trigger delivery.verify`；失败时修复并重跑，不绕过门禁、不代发。安全不变量见 README「安全与健壮性约定」；`trigger` 受命令 allowlist 约束，PR 不可信 checkout 不执行交付门禁。改动代码后同步归属 code 节点 `docs` 字段列出的文档，并在交付前用 `go run ./cmd/freshfish docs HEAD` 自查。
