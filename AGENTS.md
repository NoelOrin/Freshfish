# Freshfish

仓库治理门控 CLI：被 Git hook 与 CI 调用的检测引擎。以 `.freshfish/` 为唯一事实来源，回答「文件归谁管、代码改了要复核哪些文档与测试、交付前检查是否通过」。动手前先读 [ARCHITECTURE.md](ARCHITECTURE.md) 了解结构与不变量。

## 技术定位

- **hook 触发，CLI 检测，Agent 处理策略**：本 CLI 的核心入口是 Git hook 与 CI——lefthook `pre-commit` 跑 `docs --staged`、`tests --staged`、`refs`，`pre-push` 跑 `trigger delivery.verify`；CI 在 PR 上跑 `docs`、`tests`、`refs`，push 与 tag 跑 `trigger delivery.verify`。hook 只负责触发并按退出码阻断；CLI 只负责按治理图检测并输出待复核清单或问题；复核文档与测试、决定是否修改、执行 `confirm`、补齐归属与绑定等策略由 Agent 决定。CLI 不安装也不托管 hook。
- **为 hook 调用而设计**：零依赖 Go 单二进制，启动快；纯图命令（locate/show/check 等）不扫描源码/AST、不调 Git、不启子进程；退出码 `0` 放行 / `1` 阻断（待复核或有问题） / `2` 用法或配置错误；stdout 只留 JSON（帮助除外），提醒与子进程输出走 stderr；`trigger` 仅执行 allowlist 内命令且不经 shell。
- **只提醒不代劳**：门禁只判定「是否复核/确认」，不评判文档或测试是否腐化，也不强制修改文件；Agent 依据 `reviews`、`unowned`、`unbound` 输出完成复核、确认或补齐归属绑定。

## 开发基调

- **长期主义，面向维护**：结构问题用重构解决，不留兼容分支、兜底补丁、特例和历史包袱；修 Bug 先找根因；不写只有单一调用、无复用价值的私有 helper。
- **SSOT**：归属、绑定、编排只写在 `.freshfish/nodes/*.json`；`paths.json`、`*.mmd` 是派生物，`.freshfish/confirmations/<code>.json` 是 `confirm` 写入的按 code 确认记录，均只由 CLI 生成/更新，不手改。命令元数据与内置帮助只维护在 `cmd/freshfish/help.go`。
- **按需读取，保持轻量**：查图先 `locate` 再 `show`，不整读节点目录；Go 标准库实现，不引入第三方 Go 依赖。
- **深度封装，边界校验**：不变式收在唯一边界内——`gitContext`（全部 Git 调用）、`Store`/`OpenRoot`（图读取）、`trigger` allowlist（外部来源、不经 shell）、`confirm` 原子写、`isSafeRepoPath`（文档链接）；内部信任。改动不得破坏 README「安全与健壮性约定」。
- **保持紧凑**：单文件接近 1000 行按职责/层次/领域拆分；改动完成后复审架构分叉、职责不清、过度实现；及时删除无效代码。

## 定位与治理图

先用 `go run ./cmd/freshfish locate <仓库相对路径>` 定位代码和模块；需要一次定位多个路径时用 `go run ./cmd/freshfish locate-many <path>...`（返回以路径为键的对象，未命中为 `null`），避免逐条重复解析索引。再用 `go run ./cmd/freshfish show <节点ID>` 只看当前所需节点。若已知事件，使用 `events` 找到编排入口。不要一次加载整个节点目录。

需要命令清单、退出码或参数说明时，运行 `go run ./cmd/freshfish help`；单个命令用 `go run ./cmd/freshfish help <command>` 查看内置英文帮助。

## 复核与门禁

本仓库用 lefthook 挂了本地 Git hook（配置见 `lefthook.yml`，克隆后 `lefthook install`，或 `npm install` 经 `prepare` 安装）：pre-commit 跑 `go run ./cmd/freshfish docs --staged`、`tests --staged` 与 `refs`，pre-push 跑 `trigger delivery.verify`。门禁失败要修好再提交或推送，不绕过。

外部 hook 只负责触发 CLI 做检测，具体处理策略由 Agent 决定。代码变更后门控会提醒复核文档（`go run ./cmd/freshfish docs HEAD`，提交前可用 `--staged`，CI/推送用 `--auto`）与绑定测试（`go run ./cmd/freshfish tests HEAD`）：顺着输出 `reviews` 里的 `changedFiles`/`changedDocs`/`changedTests`/`impactedBy`、绑定文档/绑定测试、`docNodes` 的 `owner`/`review` 与 `module` 的 `duty`/`boundary`，逐个判断是否需要更新，需要就改、不需要就保持原样，并给出判断结论。分类优先级是 docs 绑定 → tests 绑定 → 路径归属，没有 `*_test.go` 特判；只有直接源码变更沿 `dependsOn` 反向边传播为下游的 `impactedBy`。复核完成后按点名方式运行 `go run ./cmd/freshfish confirm <code>...`（至少一个 code 参数，去重排序；参数必须是 code 节点）写入 `.freshfish/confirmations/<code>.json`，门控才放行；`verify` 只读校验所有绑定了 docs/tests 的 code，缺失或摘要变化退出 1、记录损坏退出 2。CLI 不计算腐化程度，也不要求必须改文档或测试文件。`refs` 会列出无 code 归属（`unowned`）与未绑定到任何 `code.docs` 的 Markdown 文档（`unbound`），并跳过代码围栏与行内代码；`ignore` 与 `docsSiteRoot` 来自 `.freshfish/config.json`（ignore 只收窄 refs 扫描，不影响归属、声明存在性与摘要），由 Agent 决定归属与绑定策略（补 `paths`、doc 节点与 `docs` 绑定，再重建索引）。

## 分支与交付

分支按 `feature/* → dev-MMDD → release` 流转，规范见 README「分支管理」；`release` 是唯一主干且不直接提交，短命 `feature` 合并后即删。

修改模块职责时，由当前 Agent 更新对应模块节点的 `duty`、`boundary` 并同步 `summary`。移动实现或变更归属时，更新对应代码节点的 `paths`（支持字面文件、目录前缀与 glob）并按 README 重建索引；新增/删除绑定文件同步 `docs`/`tests` 键（必须显式出现，可空数组）。交付前运行 `go run ./cmd/freshfish trigger delivery.verify`（步骤链 validate → docs `--auto` → tests `--auto` → refs → verify → test）；失败时修复并重跑，不绕过门禁、不代发。安全不变量见 README「安全与健壮性约定」；`trigger` 的 allowlist 只来自内置集合、用户配置 `freshfish/config.json` 与 `FRESHFISH_ALLOW`，仓库配置不能扩权，步骤支持 `dir`/`timeout`；PR 不可信 checkout 不执行交付门禁。改动代码后同步归属 code 节点 `docs` 字段列出的文档，并在交付前用 `go run ./cmd/freshfish docs HEAD`（或 `--auto`）自查；复核后 `confirm <code>...` 写记录，不要手改 `.freshfish/confirmations/`。