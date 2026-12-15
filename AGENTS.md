# AgentGuard

先用 `go run ./cmd/agentguard locate <仓库相对路径>` 定位代码和模块，再用 `go run ./cmd/agentguard show <节点ID>` 只看当前所需节点。若已知事件，使用 `events` 找到编排入口。不要一次加载整个节点目录。

分支按 `feature/* → dev-MMDD → release` 流转，规范见 README「分支管理」；`release` 是唯一主干且不直接提交，短命 `feature` 合并后即删。

修改模块职责时，由当前 Agent 更新对应模块节点的 `duty`、`boundary` 并同步 `summary`。移动实现或变更归属时，更新对应代码节点的 `paths` 并按 README 重建索引。交付前运行 `go run ./cmd/agentguard trigger delivery.verify`；失败时修复并重跑，不绕过门禁、不代发。改动代码后同步归属 code 节点 `docs` 字段列出的文档，并在交付前用 `go run ./cmd/agentguard docs HEAD` 自查。
