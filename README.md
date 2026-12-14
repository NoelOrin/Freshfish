# AgentGuard

独立 Go CLI：Agent 按任务路径加载上下文，测试和 CI 执行可机械判定的架构规则。不绑定 Agent 平台，需要 Go 1.24 或更高版本。

```sh
go build -o ./bin/agentguard ./cmd/agentguard
./bin/agentguard route internal/route/route.go
./bin/agentguard check ./...
```

## 接入 Agent

让 Agent 启动时读仓库根 `AGENTS.md`，定位目标路径后，从根目录调用 `agentguard route <仓库相对路径>`。在 `AGENTS.md` 中维护一个路由表，例如：

```markdown
## Context routes

| Path | Lessons | Style | Contract |
| --- | --- | --- | --- |
| internal/orders | docs/LESSONS.md | docs/GO.md | docs/ORDERS.md |
```

`## Context routes` 是保留标题，全文只出现一行（包括代码示例）。表格使用纯文本仓库相对路径（不加 Markdown 链接或反引号）。按目录路径段匹配最具体的一行，目标文件可以尚未创建。只读取该行的三份 Markdown；不匹配不回退到全仓加载。所选文档不可读时，不输出部分上下文。

## 接入 Go 测试与 CI

CI 在仓库根执行 `agentguard check ./...` 即可。要让 `go test` 一并检查，在测试环境的 `PATH` 中放入用本仓库构建的 `agentguard`，把 [门禁测试](testdata/gate/architecture_test.go) 复制到目标模块的 `architecture/` 下，然后运行 `go test -count=1 ./...`，避免复用先前的架构检查结果。普通 `go build` 不运行守卫。

`no-eager-regexp` 检查当前构建环境下选中的包及其测试源码，识别包级 `var` 初始化表达式中对标准库 `regexp.Compile` / `regexp.MustCompile` 的直接调用。支持别名和点导入；不追踪函数体、`init`、立即执行的闭包或间接调用。跨平台约束如有需要，应在各目标构建环境分别执行检查。

退出码：`0` 成功，`1` 无路由或有规则违规，`2` 用法、配置或加载错误。诊断写到 stderr。

## 规则如何晋升

交付时由 Agent 调用路由、由测试阻断违规，无需人工逐次确认。复盘时用可复现的失败或返工作为证据：先记入 `LESSONS`，再把能稳定判定的约束提为带正反例的测试或 AST 规则。规则晋升和对外发布仍由维护者决定；CLI 不写回约束、不代发。
