# Freshfish 治理模型 v2 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 按 `2026-12-25-governance-v2-design.md` 落地治理模型 v2：glob 归属与依赖影响面、module 1:N code、按 code 局部确认、`--auto` 基线、refs 配置化与 trigger 外部 allowlist。

**Architecture:** 图引擎 `internal/graph` 负责节 schema、glob/ignore 匹配、Locator 归属、依赖/模块查询与 `Trigger` 的 `RunSpec`；CLI `cmd/freshfish` 负责确认记录、变更集分类与依赖传播、docs/tests/refs 门禁、allowlist 与进程执行。确认记录为 `.freshfish/confirmations/<code>.json`，摘要覆盖 code 依赖闭包的归属文件加自身绑定文档/测试。

**Tech Stack:** Go 1.24 标准库（无第三方依赖）、Node >=18（npm 启动器测试）。

**Spec:** `docs/superpowers/specs/2026-12-25-governance-v2-design.md`

## Global Constraints

- 零第三方 Go 依赖；单二进制；不引入 shell。
- 退出码：0 成功/通过；1 阻断；2 用法、图、配置或执行错误。stdout 只留 JSON（帮助与 `graph` 除外）；提醒与子进程输出走 stderr。
- 全部 Git 调用经 `gitContext`；图读取限定 `.freshfish/` 子根；确认记录原子写（临时文件 + fsync + rename）。
- 纯图命令（`events/show/locate/locate-many/index/check/graph`）不扫描源码、不调 Git、不启子进程。
- 确认记录路径 `.freshfish/confirmations/<code>.json`，必须从变更集与摘要计算中排除，避免确认动作自身触发门禁。
- 无兼容层：旧 `docs.lock.json`、`lock` 命令、`Index.Locate` 直接删除。
- 当前工作区在 `release` 上已有未提交改动；本计划不执行 `git commit`，每个任务以相关测试通过为检查点，交付门禁在最后一个任务统一跑。
- 每个任务同时更新因 schema 变化而失效的测试 fixture（`newGraph` 与 `graph_test.go` 的 `def` 辅助）。

## Review Focus

1. 确认记录损坏（非 JSON、未知字段、`version != 1`、缺 digest）：`verify`/门禁必须报错退出 2，不能当作未确认或通过。由 Task 4 的 `TestVerifyRejectsMalformedRecord` 覆盖。
2. `.freshfish/confirmations/*.json` 进入变更集或摘要：确认一次会让 code.graph 立即变更或摘要漂移。由 Task 4 的 `TestConfirmationFilesExcludedFromChangesAndDigest` 覆盖。
3. 路径边界输入（`../x`、含 glob 元字符的普通路径、被 ignore 的目录）：`Locate` 必须拒绝越界并保持确定性；ignore 只豁免 refs。由 Task 1 / Task 6 覆盖。
4. 删除绑定文件或空环境变量：删除后摘要应变化且 refs 报缺失；`FRESHFISH_BASE=""` 视为未设置。由 Task 4 / Task 5 覆盖。
5. 命令执行边界：未授权命令、`dir` 越界/不存在、超时：必须分别表现为退出 2、退出 2、步骤失败（blocked）。由 Task 7 覆盖。

---

### Task 1: 路径模式与 Locator

**Files:**
- Create: `internal/graph/pattern.go`
- Create: `internal/graph/pattern_test.go`
- Modify: `internal/graph/graph.go`（删除 `Index.Locate`；`Build` 用 Locator 关联 doc 路径；导出不再需要的旧方法删掉）
- Modify: `internal/graph/graph_test.go`
- Modify: `cmd/freshfish/main.go`、`sync.go`、`docs.go`、`refs.go`、`lock.go`（把 `idx.Locate` 调用改为 `graph.NewLocator(idx)` 后的 `Locate`）
- Modify: 对应 `*_test.go`（`lock_test.go`、`graph_test.go`、`main_test.go` 等调用 `Index.Locate` 的地方）

**Interfaces:**
- Produces:
  - `type Pattern struct{ ... }`
  - `func CompilePattern(raw string) (Pattern, error)`：空串报错；含 `*`/`?` 按 glob 编译，否则字面模式。
  - `func (p Pattern) Match(file string) bool`
  - `type Locator struct{ ... }`
  - `func NewLocator(idx Index) (*Locator, error)`
  - `func (l *Locator) Locate(p string) (Match, bool)`
  - `func (l *Locator) LocateKey(p string) (key string, m Match, ok bool)`
- 匹配语义（按 spec「路径匹配」）：
  - 字面且以 `/` 结尾：目录前缀；字面且不以 `/` 结尾：精确文件；
  - `*` = `[^/]*`，`?` = `[^/]`，`**` = `.*`，其中 `**/` = `(?:.*/)?`（可匹配零层目录）；整串锚定；
  - 优先级：精确文件 > 目录前缀（最长） > glob（字面字符数多者优先 → pattern 更长 → pattern 字典序更小）；
  - `Locate`/`LocateKey` 对非 `RepoPath` 返回 `false`。

- [ ] **Step 1: 写失败测试**

`internal/graph/pattern_test.go` 至少包含：
```go
func TestPatternMatching(t *testing.T) {
    // 断言：
    // CompilePattern("cmd/ok/").Match("cmd/ok/a.go") == true，Match("cmd/okx/a.go") == false
    // CompilePattern("cmd/ok/a.go") 只匹配精确路径
    // CompilePattern("cmd/*/a.go") 匹配 cmd/ok/a.go，不匹配 cmd/ok/sub/a.go
    // CompilePattern("docs/**") 匹配 docs/a/b.md
    // CompilePattern("**/*.md") 同时匹配 README.md 与 docs/a.md
    // CompilePattern("") 返回错误
}
func TestLocatorPrecedence(t *testing.T) {
    // Index{"src/":{Code:"root"}, "src/lib/":{Code:"lib"},
    //       "src/lib/main.go":{Code:"main"}, "src/lib/**":{Code:"glob"},
    //       "pkg/**":{Code:"pkg"}, "pkg/pay/**":{Code:"pay"}}
    // src/lib/main.go -> main；src/lib/new.go -> lib；
    // pkg/pay/x.go -> pay；pkg/x.go -> pkg；
    // Locate("../x") 与 Locate("") 返回 false
    // LocateKey 返回实际命中的 key
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/graph/ -run 'TestPattern|TestLocator' -count=1`
Expected: FAIL（`CompilePattern`、`Locator` 未定义）。

- [ ] **Step 3: 实现 `pattern.go` 与 `graph.go` 调整**

- `pattern.go` 实现 Pattern/Locator；`NewLocator` 把所有 key 分类为字面精确、字面前缀、glob 三组，glob 预编译 `regexp`，并记录字面字符数。
- `graph.go`：删除 `(Index).Locate`；`Build` 生成 output 后构造 Locator，doc 路径改用 `LocateKey` 定位所属 key 并把 doc ID 追加到 `output[key].Docs`；文档路径无归属仍报 `doc path %q has no code owner`；重复 pattern 仍按现有 `claimed` 规则报 `claimed by`。
- `Index` 的 JSON 结构保持不变（`pattern → Match`）。

- [ ] **Step 4: 更新调用方**

- `main.go` 的 `locate` / `locate-many`、`sync.go`、`docs.go`、`refs.go`、`lock.go` 中的 `idx.Locate(...)` 全部改为先 `loc, err := graph.NewLocator(idx)` 再 `loc.Locate(...)`；错误走退出 2。
- `graph_test.go` 的 `idx.Locate` 用法改为 helper `mustLocator(t, idx)`；`TestLocatePrefersExactThenDeepestDirectory` 改用 Locator。
- 新增 `TestBuildDocPathMatchesGlobOwner`：doc 路径落在 glob 归属范围内时，`Locate` 返回的 `Match.Docs` 含该 doc ID。

- [ ] **Step 5: 运行测试**

Run: `go test ./internal/graph ./cmd/freshfish -count=1`
Expected: PASS。

---

### Task 2: 图模型 v2（配置、字段、上限、module 1:N、step code）

**Files:**
- Create: `internal/graph/config.go`
- Modify: `internal/graph/graph.go`（常量上限、Node/Step 字段、`Store.Node` 键存在检测、`validate`、`Build` 跨节点校验）
- Modify: `internal/graph/graph_test.go`（`def` helper 与所有 workflow/module/code fixture）
- Modify: `cmd/freshfish/main_test.go`（`newGraph` fixture）
- Modify: `.freshfish/nodes/workflow.delivery.json`（每个 step 加 `"code"`，映射见下）
- Modify: `.freshfish/nodes/code.docs-site.json`（补 `"tests": []`）

**Interfaces:**
- Produces:
  - `type Config struct { Ignore []string `json:"ignore,omitempty"`; DocsSiteRoot string `json:"docsSiteRoot,omitempty"`; BaseRef string `json:"baseRef,omitempty"` }`
  - `func (s Store) Config() (Config, error)`：文件不存在返回零值；严格解码（未知字段拒绝）；`Ignore` ≤128 且每项 `CompilePattern` 成功；`DocsSiteRoot` 非空时 `RepoPath` 合法；`BaseRef` 非空时 `TrimSpace` 后非空。
  - `func ValidCommandName(name string) bool`：非空、不等于 `.`/`..`、不含 `/` `\` 空白与 NUL。
- 模型改动：
  - 常量：`maxItems=128`，`maxTools=64`，`maxSummary=2048`，`maxKnowledge=4096`，`maxBody=16384`，`maxTool=256`，节点文件读取上限 `65536`，配置文件上限 `65536`。
  - `Node` 新增 `DependsOn []string`、`Dir string`、`Timeout string`；`Step` 新增 `Code string`。
  - code 节点必须出现 `docs` 与 `tests` 两个 JSON 键（内容可为空数组）；`Store.Node` 通过原始 JSON 对象键检测并记录未导出标志供 `validate` 判断，缺失时报错包含 `requires docs and tests`。
  - code：`paths` 1–128；`command` 可省略；有 `command` 时 `ValidCommandName(command[0])` 必须为真；`dir` 非空时 `RepoPath` 合法；`timeout` 非空时 `time.ParseDuration` 成功且 >0；`dependsOn` 每项合法 ID、非自身、无重复。
  - module：`refs` 长度 1–128；`Build` 建立 code→module 映射，同一 code 被多个 module 引用报 `already owned`，code 无 module 报 `no owning module`；`businesses[module]` 逻辑保留。
  - workflow step：`Build` 校验 `step.Code` 位于 `business.Refs[0]` 的 module `refs` 中，且该 code 存在、kind=code、`command` 非空；否则报错。
  - `Build` 开头调用 `s.Config()` 校验配置（缺失合法）。

- [ ] **Step 1: 写失败测试**

`internal/graph/graph_test.go` 新增（保留表驱动风格）：
```go
func TestCodeRequiresDocsAndTestsKeys(t *testing.T) // 缺 docs 或 tests 键报错；显式空数组通过
func TestModuleMayOwnManyCodes(t *testing.T)       // module refs ["code","code2"]；Build 成功；Locate 各自归属
func TestWorkflowStepRequiresOwnedCodeAndCommand(t *testing.T) // step code 不在 module refs / code 无 command 报错
func TestCodeExecutionFields(t *testing.T)         // dir "../x" 报错；timeout "0s"/"bad" 报错、"2m" 通过；command[0] "/bin/sh" 报错；dependsOn 自身/重复报错
func TestLimitsV2(t *testing.T)                    // summary 1000B 通过、2049B 报错；paths 33 项通过、129 项报错
func TestConfigStrictAndValidation(t *testing.T)   // 缺失零值；未知字段报错；ignore 空串/超 128 报错；docsSiteRoot "../x" 报错
```
同时更新 `def` helper：`kind == "code"` 时自动补 `"docs":[],"tests":[]`（需要缺键的测试用原始 `MapFile` 写）；所有 workflow fixture 的 step 加 `"code":"<对应 module 唯一 code>"`。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/graph/ -run 'TestCodeRequires|TestModuleMayOwn|TestWorkflowStepRequires|TestCodeExecution|TestLimitsV2|TestConfigStrict' -count=1`
Expected: FAIL（字段与校验尚未实现）。

- [ ] **Step 3: 实现模型与校验**

按 Interfaces 修改 `config.go` 与 `graph.go`。注意：
- `Node` 键存在检测在 `Store.Node` 完成：先读原始字节（复用大小上限），用 `map[string]json.RawMessage` 检查 `docs`/`tests` 键，再按现有严格解码流程（`DisallowUnknownFields` + 尾随内容检查）解码。
- `Build` 校验顺序确定：节点读取（按 ID 排序）→ events → 配置 → module/business/doc 引用 → workflow step → 组装 index。

- [ ] **Step 4: 迁移 fixture 与本仓节点**

- `cmd/freshfish/main_test.go` 的 `newGraph`：`workflow.ok` step 加 `"code":"code.ok"`，`workflow.no` step 加 `"code":"code.no"`；`code.no` 加 `"docs":[],"tests":[]`。
- `.freshfish/nodes/workflow.delivery.json` 各 step 增加：`validate→code.graph`、`docs→code.docs`、`tests→code.docs-tests`、`refs→code.docs-refs`、`lock→code.docs-lock`、`test→code.cli`。
- `.freshfish/nodes/code.docs-site.json` 增加 `"tests": []`。

- [ ] **Step 5: 运行测试**

Run: `go test ./internal/graph ./cmd/freshfish -count=1`
Expected: PASS（此时 `TestStoredDeliveryDiagram` 仍应通过，step id 未变）。

---

### Task 3: 依赖/模块查询与 Trigger `RunSpec`

**Files:**
- Modify: `internal/graph/docs.go`（或新建 `internal/graph/bindings.go` 并迁移 `Bindings`/`DocBindings`/`TestBindings`）
- Modify: `internal/graph/workflow.go`
- Modify: `internal/graph/graph_test.go`
- Modify: `cmd/freshfish/main.go`（trigger 回调签名适配）
- Modify: `cmd/freshfish/main_test.go`（若有直接调用 Trigger 的测试）

**Interfaces:**
- Produces:
  - `func (s Store) Depends() (map[string][]string, error)`：每个声明了 `dependsOn` 的 code 映射到其依赖列表（拷贝）。
  - `func (s Store) CodeModules() (map[string]string, error)`：code ID → 拥有它的 module ID。
  - `type RunSpec struct { Step string; Argv []string; Dir string; Timeout time.Duration }`
  - `func (s Store) Trigger(ctx context.Context, event string, run func(context.Context, RunSpec) (bool, error)) (string, error)`
- Trigger 每步解析 code 的 `command`、`dir`、`timeout`（`time.ParseDuration`），回调收到 `RunSpec{Step: stepID, Argv: command, Dir: dir, Timeout: timeout}`；pass/fail 语义不变。

- [ ] **Step 1: 写失败测试**

`graph_test.go` 增加：
```go
func TestDependsAndCodeModules(t *testing.T) // module 1:N；Depends 返回声明依赖；CodeModules 覆盖所有 code
func TestTriggerPassesRunSpec(t *testing.T)  // code 声明 command/dir/timeout；回调断言 Step/Argv/Dir/Timeout
```
并把现有 Trigger 测试回调改为 `func(context.Context, RunSpec) (bool, error)`。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/graph/ -run 'TestDependsAndCodeModules|TestTriggerPassesRunSpec|TestFlow|TestTrigger' -count=1`
Expected: FAIL（`RunSpec` 等未定义）。

- [ ] **Step 3: 实现**

- `Depends`/`CodeModules` 各自一次遍历 `nodes/`（与 `Bindings` 同样的严格读取）；`CodeModules` 只遍历 module 节点 refs。
- `workflow.go`：Trigger 用 `RunSpec` 回调；解析 timeout 失败返回错误；`cmd/freshfish/main.go` 的 trigger 回调改为取 `spec.Argv`（本任务仍用旧内置 allowlist，dir/timeout 执行在 Task 7 接入）。

- [ ] **Step 4: 运行测试**

Run: `go test ./internal/graph ./cmd/freshfish -count=1`
Expected: PASS。

---

### Task 4: 确认记录、摘要与 `confirm` / `verify`

**Files:**
- Delete: `cmd/freshfish/lock.go`、`cmd/freshfish/lock_test.go`
- Create: `cmd/freshfish/confirm.go`、`cmd/freshfish/confirm_test.go`
- Modify: `cmd/freshfish/main.go`（`confirm` 传 `args[1:]`；`lock` 分发改为 `verify`）
- Modify: `cmd/freshfish/help.go`（`confirm <code>...` variadic；删除 `lock`，新增 `verify`）
- Modify: `cmd/freshfish/gitcontext.go`（`filterLock` → 排除 `.freshfish/confirmations/` 前缀，改名 `filterGenerated`）
- Modify: `cmd/freshfish/gitcontext_test.go`、`cmd/freshfish/sync_test.go`、`cmd/freshfish/nongit_test.go`、`cmd/freshfish/main_test.go`（命令清单 `lock→verify`）
- Modify: `cmd/freshfish/docs.go` / `tests.go`（`confirmedByLock` 改为 `confirmedByRecords`）

**Interfaces:**
- Produces（均位于 `confirm.go`）：
  - `const confirmationsDir = ".freshfish/confirmations"`
  - `type confirmation struct { Version int `json:"version"`; Commit string `json:"commit"`; ConfirmedAt string `json:"confirmedAt"`; Digest string `json:"digest"` }`
  - `func confirmationPath(code string) string` → `filepath.Join(confirmationsDir, code+".json")`
  - `func isConfirmationPath(p string) bool` → `strings.HasPrefix(p, confirmationsDir+"/")`
  - `func readConfirmation(code string) (confirmation, bool, error)`：缺失返回 `false,nil`；严格解码、未知字段报错、`Version==1`、digest 以 `sha256:` 开头，否则返回错误。
  - `func writeConfirmation(code string, c confirmation) error`：`MkdirAll` + `MarshalIndent` + 换行 + `writeAtomic`（从旧 `lock.go` 迁移）。
  - `func computeDigests(files []string, loc *graph.Locator, depends map[string][]string, bindings map[string][]string, codes []string) (map[string]string, error)`：对每个请求 code 取 `{code} ∪ depends 传递闭包` 内所有 code 的归属文件（`files` 中能被 `loc.Locate` 命中的文件，跳过 `isConfirmationPath`），加上 `bindings[code]`，去重排序，按 `path\0len\0content\0` 喂 sha256，缺失文件跳过，返回 `"sha256:"+hex`。
  - `func confirmedByRecords(ctx context.Context, s graph.Store, scope changeScope) (map[string]bool, error)`：读取 `gitFiles` 与 `readConfirmation`，对 `scope` 中涉及的 code 比较摘要。
  - `func runConfirm(ctx context.Context, s graph.Store, stdout, stderr io.Writer, codes []string) int`
  - `func runConfirmWith(s graph.Store, stdout, stderr io.Writer, files []string, commit string, codes []string) int`
  - `func runVerify(ctx context.Context, s graph.Store, stdout, stderr io.Writer) int`
  - `func runVerifyWith(s graph.Store, stdout, stderr io.Writer, files []string) int`
- 行为：
  - `confirm <code>...`：每个参数必须是存在的 code 节点（`s.Node(id)` 且 `Kind=="code"`），非法退出 2；去重排序；写记录 `{1, head, time.Now().UTC().Format(time.RFC3339), digest}`；stdout `{"confirmed":[...]}`；无参由 arity 返回 usage 退出 2。
  - `verify`：检查所有 `docs` 或 `tests` 非空的 code（`Bindings` 两表 key 的并集）；记录缺失=`missing confirmation`、摘要不符=`digest changed`；stdout `{"checked":N,"issues":[{"code","reason"}]}`；stderr `%s: %s; run freshfish confirm %s`；有问题退出 1。
  - `docs`/`tests` 的 `confirmed` 使用 `confirmedByRecords`。
  - `gitChanged`/`gitStaged` 过滤 `isConfirmationPath`。

- [ ] **Step 1: 写失败测试**

`confirm_test.go` 至少包含：
```go
func TestConfirmWritesPerCodeRecords(t *testing.T) // 确认指定 code 只写该文件；verify 全通过
func TestConfirmRequiresCodeIDs(t *testing.T)      // 无参 exit 2 usage；confirm module.ok exit 2；不写文件
func TestVerifyMissingAndDigestChange(t *testing.T)// 缺失 missing；改绑定文档/源码/测试后 digest changed；删除文件不 hard-fail 且摘要变化
func TestDigestIncludesDependencyClosure(t *testing.T)// B dependsOn A：改 A 归属文件使 B 摘要变化；改 A 绑定文档不使 B 摘要变化
func TestConfirmationFilesExcludedFromChangesAndDigest(t *testing.T) // gitChanged/gitStaged 过滤；computeDigests 不看 confirmations 文件
func TestVerifyRejectsMalformedRecord(t *testing.T)// version 2、未知字段、尾随内容 → 错误退出 2
func TestConfirmedByRecords(t *testing.T)          // 确认后未变 true；改源码后 false
```
测试 fixture：需要两个有绑定的 code 时在 temp graph 里修改 `code.no` 补 `"docs":["docs/no.md"],"tests":["cmd/no/x_test.go"]` 并写文件、重建 index。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./cmd/freshfish/ -run 'TestConfirm|TestVerify|TestDigestIncludes|TestConfirmationFiles|TestConfirmedBy' -count=1`
Expected: FAIL（`runConfirmWith` 等未定义）。

- [ ] **Step 3: 实现 `confirm.go` 并接入**

- 迁移 `writeAtomic`；实现上述函数。
- `main.go`：`case "confirm": code = runConfirm(ctx, s, stdout, stderr, args[1:])`；`case "verify": code = runVerify(ctx, s, stdout, stderr)`；删除 `lock` case。
- `help.go`：命令表中 `confirm` 为 `args:"<code>...", nargs:1, variadic:true`，`verify` 替换 `lock`（summary 说明校验确认记录）；更新 `docs`/`tests` 参数文案留到 Task 5（此处不改 arity）。
- `gitcontext.go`：用 `isConfirmationPath` 过滤；`gitFiles` 不过滤（确认/校验自身读取全量文件集，摘要内部跳过）。
- `sync.go` 的 `reviewBindings` 保留供 `computeDigests` 使用。
- `docs.go` / `tests.go`：`confirmedByLock` 引用替换为 `confirmedByRecords`；`confirmedByRecords` 本任务对 `scope.ByCode` 的 code 计算 digest 并读记录（Task 5 扩展字段后更新为所有涉及 code）。
- 更新 `nongit_test.go` 的 `lock`→`verify`、`confirm`→`confirm code.ok`；`main_test.go` 的 `TestHelp`/`TestCommandHelp` 命令清单 `lock`→`verify`；`gitcontext_test.go` 的 `docsLockPath` 断言改为确认记录路径。

- [ ] **Step 4: 运行测试**

Run: `go test ./cmd/freshfish -count=1`
Expected: PASS。

---

### Task 5: 变更分类、依赖传播、`--auto` 基线与 docs/tests 门禁

**Files:**
- Modify: `cmd/freshfish/sync.go`、`docs.go`、`tests.go`、`gitcontext.go`、`confirm.go`（`confirmedByRecords` 请求 code 集合）
- Modify: `cmd/freshfish/sync_test.go`、`main_test.go`、`tests_gate_test.go`
- Modify: `cmd/freshfish/git_test.go`（upstream/过滤测试）

**Interfaces:**
- `changeScope` 新字段：
```go
type changeScope struct {
    Base         string
    Changed      int
    ChangedSet   map[string]bool
    Locate       *graph.Locator
    DocBindings  map[string][]string
    TestBindings map[string][]string
    Depends      map[string][]string
    Modules      map[string]string
    ChangedFiles map[string][]string
    ChangedDocs  map[string][]string
    ChangedTests map[string][]string
    ImpactedBy   map[string][]string
}
```
- `loadChangeScope(ctx, s, stderr, base, changed)`：
  - `base == "--auto"` 时调用 `resolveBase(ctx, s, "--auto")`，用解析结果作为实际 base（报告 `base` 字段写解析后的值）；`base == "--staged"` 保持；其他 `-` 开头或空报 `invalid base`。
  - 分类优先级：文件在某 code 的 `docs` → 追加 `ChangedDocs[code]`；否则在某 code 的 `tests` → 追加 `ChangedTests[code]`；否则 `Locate` 命中 → 追加 `ChangedFiles[code]`。（无 `*_test.go` 特判。）
  - 列表排序；`ImpactedBy`：对每个 `ChangedFiles` 种子按 code 排序，沿 `Depends` 的反向边 BFS（visited 初始含种子，环路不把种子列入自身），把种子追加到每个受影响 code 的 `ImpactedBy`。
- `func resolveBase(ctx context.Context, s graph.Store, base string) (string, error)`：
  - 非 `--auto` 原样返回；
  - `--auto`：`FRESHFISH_BASE` 非空 → 用它；否则 `gitUpstream(ctx)` 成功 → 用它；否则 `s.Config().BaseRef` 非空 → 用它；否则报错 `no base: ...`。
- `func gitUpstream(ctx context.Context) (string, bool)`：在 `gitcontext.go` 经 `gitContext.run(ctx, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")`，失败返回 false。
- 门禁报告：
  - docs review 结构增加 `ChangedDocs []string \`json:"changedDocs"\``、`ImpactedBy []string \`json:"impactedBy,omitempty"\``；条目条件 `len(docs)>0 && (len(changedFiles)+len(changedDocs)+len(impactedBy)>0)`。
  - tests review 结构增加 `ChangedTests []string \`json:"changedTests"\``、`ImpactedBy []string \`json:"impactedBy,omitempty"\``；条目条件 `len(tests)>0 && (len(changedFiles)+len(changedTests)+len(impactedBy)>0)`。
  - `moduleReviewFor(s, scope.Modules, code)` 按 code 查 module，不再依赖变更文件。
  - `confirmedByRecords` 对 `scope` 中 `ChangedFiles/ChangedDocs/ChangedTests/ImpactedBy` 出现过的所有 code 计算摘要。
- `help.go`：`docs`/`tests` 的 args 改 `<base|--staged|--auto>`，detail 增加 `--auto` 解析顺序说明。

- [ ] **Step 1: 写失败测试**

`sync_test.go`：
```go
func TestChangeScopeV2Classification(t *testing.T) // source→ChangedFiles；doc→ChangedDocs；test→ChangedTests；owned-but-unbound *_test.go→ChangedFiles；unowned→无
func TestChangeScopeImpactPropagation(t *testing.T) // B dependsOn A：A 源变更→ImpactedBy[B]=[A]；传递 C；环路不包含种子自身；doc 变更不传播
func TestResolveBaseAuto(t *testing.T)              // FRESHFISH_BASE 优先（空串忽略）；上游；config.BaseRef；都缺失报错
func TestStagedExcludesConfirmations(t *testing.T)  // .freshfish/confirmations/code.ok.json 不进 staged；docs/tests --staged reviews 为空
```
`main_test.go` / `tests_gate_test.go` 更新：
- docs gate：`doc-only` 变成 `confirmed:false`、退出 1 且输出 `"changedDocs":["docs/ok.md"]`；`test-only`（绑定测试）仍 `reviews:[]`；`cmd/ok/extra_test.go`（owned 未绑定）成为源码变更并需复核。
- tests gate：`test-only` 变成 `confirmed:false`、退出 1 且输出 `"changedTests":["cmd/ok/x_test.go"]`；`doc-only` 仍 `reviews:[]`；`code-without-tests` 仍空。
- 新增 impacted 门禁用例：修改 fixture `code.no` 为 `dependsOn:["code.ok"]` 并加 docs/tests 绑定，改 `cmd/ok/new.go` 输出 `"impactedBy":["code.ok"]`。
- `git_test.go`：`TestGitChangedFiltersLockFile` 改为确认记录路径；增加 `TestGitUpstream`（`git branch base` + `--set-upstream-to=base` 后返回 `base`）。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./cmd/freshfish/ -run 'TestChangeScopeV2|TestChangeScopeImpact|TestResolveBaseAuto|TestStagedExcludesConfirmations|TestDocsReviewGate|TestTestsReviewGate' -count=1`
Expected: FAIL。

- [ ] **Step 3: 实现 scope、基线与门禁**

按 Interfaces 修改 `sync.go`、`docs.go`、`tests.go`、`gitcontext.go`、`confirm.go`、`help.go`。注意 stderr 提醒保持现有文案（`请复核对应文档`、`请复核对应测试`、`freshfish confirm`），测试在 Task 4 之后仍匹配。

- [ ] **Step 4: 运行测试**

Run: `go test ./cmd/freshfish -count=1`
Expected: PASS。

---

### Task 6: `refs` 配置化（ignore、docsSiteRoot、跳过代码）

**Files:**
- Create: `cmd/freshfish/markdown.go`
- Modify: `cmd/freshfish/refs.go`
- Modify: `cmd/freshfish/refs_test.go`

**Interfaces:**
- `func stripMarkdownCode(src []byte) []byte`：逐行处理，维护围栏状态（行首可选空白后以 ` ``` ` 或 `~~~` 开头，同字符围栏结束，支持任意长度 ≥3）；围栏行与围栏内内容用空行替代；围栏外删除行内代码 span（成对反引号串，含多反引号）并保留换行。
- `runRefsWith` 内部调用 `s.Config()`（错误退出 2）：
  - 编译 `cfg.Ignore` 为 `[]graph.Pattern`。
  - `presentAll` 仍由全部未删除的 git 文件构成，用于 docs/tests 声明存在性校验。
  - `all` 为过滤掉 ignore 命中路径后的文件列表，用于 `unowned`、`unbound` 与 Markdown 扫描；`report.Files = len(all)`。
  - Markdown 匹配前先 `stripMarkdownCode`。
- `repoLinkTarget(source, raw, slug, siteRoot string) (string, bool)`：以 `/` 开头的站点根链接仅在 `siteRoot != ""` 时解析为 `path.Join(siteRoot, strings.TrimPrefix(decoded,"/"))`（无扩展名补 `.md`）；`siteRoot == ""` 返回 false。

- [ ] **Step 1: 写失败测试**

`refs_test.go` 新增：
```go
func TestStripMarkdownCode(t *testing.T)      // 围栏、~~~、行内单/多反引号、未闭合围栏
func TestRefsIgnoresConfiguredPaths(t *testing.T) // config ignore ["vendor/**"]：vendor/a.go、vendor/README.md、vendor 内断链均不报；去掉 ignore 后报 unowned/unbound
func TestRefsSiteRootConfig(t *testing.T)     // 配置 docsSiteRoot 后站点根链接按前缀校验；未配置时跳过
func TestRefsMalformedConfig(t *testing.T)    // 非法 config 退出 2
```
更新 `TestRepoLinkTarget` 传 `siteRoot`：`"app/docs"` 时站点根 case 保留；新增 `""` 时站点根 case 返回 false。`repoLinkTarget` 签名变更后同步所有测试调用。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./cmd/freshfish/ -run 'TestStripMarkdownCode|TestRefsIgnores|TestRefsSiteRootConfig|TestRepoLinkTarget' -count=1`
Expected: FAIL。

- [ ] **Step 3: 实现 markdown 与 refs 调整**

按 Interfaces 修改；`runRefs` 不需要改调用（`runRefsWith` 自己读配置）。注意配置只在 refs/auto base 使用，ignore 不进入 `locate` 与门禁。

- [ ] **Step 4: 运行测试**

Run: `go test ./cmd/freshfish -count=1`
Expected: PASS（本仓测试中 refs 对自身仓库的检查将在 Task 9 更新文档后跑全量）。

---

### Task 7: `trigger` 外部 allowlist、`dir` 与 `timeout`

**Files:**
- Create: `cmd/freshfish/allow.go`
- Create: `cmd/freshfish/allow_test.go`
- Modify: `cmd/freshfish/main.go`（删除 `allowedCommands`，trigger 回调接入 allowlist 与执行）
- Modify: `cmd/freshfish/help.go`（`trigger` detail）
- Modify: `cmd/freshfish/main_test.go`（trigger 用例）

**Interfaces:**
- `func effectiveAllowlist() (map[string]bool, error)`：
  - 启动集合 `{"go","true","false"}`；
  - 用户配置 `os.UserConfigDir()/freshfish/config.json`：文件不存在忽略；严格解码字段 `{"allow":["npm","node"]}`（未知字段报错）；每项必须 `graph.ValidCommandName`；
  - 环境变量 `FRESHFISH_ALLOW`：逗号分隔，去空白、忽略空项；每项必须 `graph.ValidCommandName`；
  - 并集返回。
- `main.go` trigger 分支：
  - 进入 `s.Trigger` 前调用 `effectiveAllowlist()`，错误打印 stderr 退出 2。
  - 回调签名 `func(ctx context.Context, spec graph.RunSpec) (bool, error)`：
    - `spec.Argv` 为空或 `spec.Argv[0]` 不在 allowlist → 返回错误 `command not allowed: ...`（触发退出 2）；
    - `runCtx, cancel := context.WithTimeout(ctx, spec.Timeout)`（Timeout>0 时）；
    - `cmd := exec.CommandContext(runCtx, spec.Argv[0], spec.Argv[1:]...)`；`cmd.Dir = spec.Dir`；`cmd.Stdout/Stderr = stderr`；
    - `runCtx.Err()==context.DeadlineExceeded && ctx.Err()==nil` → `fmt.Fprintf(stderr, "step %s: timeout\n", spec.Step)`，返回 `(false, nil)`（步骤失败）；
    - `ctx.Err()!=nil` → 返回 `(false, ctx.Err())`；
    - `*exec.ExitError`：退出码 <0 返回 `(false, err)`，否则 `(false, nil)`；
    - 其他启动错误返回 `(false, err)`。

- [ ] **Step 1: 写失败测试**

`allow_test.go`：
```go
func TestEffectiveAllowlistDefaults(t *testing.T)    // HOME 指向空临时目录，无 env：只有 go/true/false
func TestEffectiveAllowlistUserConfig(t *testing.T)  // HOME 下 Library/Application Support 或 .config 无法跨平台猜测时通过 userConfigPath helper 写文件：allow 生效；非法项/未知字段/坏 JSON 报错
func TestEffectiveAllowlistEnv(t *testing.T)         // FRESHFISH_ALLOW="npm, node,, cargo" 生效；含空格/斜杠项报错
```
（`userConfigPath()` 作为内部 helper：`filepath.Join(os.UserConfigDir(), "freshfish", "config.json")`；测试用 `t.Setenv("HOME", t.TempDir())` 与 `t.Setenv("XDG_CONFIG_HOME", "")`。）

`main_test.go`：
```go
func TestTriggerRejectsUnallowedCommand(t *testing.T) // fixture code command ["npm","test"]：未授权退出 2、stderr 含 not allowed
func TestTriggerDirAndTimeout(t *testing.T)           // FRESHFISH_ALLOW=sleep 后 command ["sleep","5"], timeout "100ms" → exit 1 blocked、stderr 含 "step run: timeout"；dir 不存在/越界退出 2
func TestRepoConfigCannotAllowCommands(t *testing.T)  // .freshfish/config.json 写 allow 字段：check/trigger 报配置错误
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./cmd/freshfish/ -run 'TestEffectiveAllowlist|TestTriggerRejectsUnallowed|TestTriggerDirAndTimeout|TestRepoConfigCannotAllow' -count=1`
Expected: FAIL。

- [ ] **Step 3: 实现 allowlist 与执行**

按 Interfaces 实现 `allow.go`、修改 `main.go` 与 `help.go`。`help.go` 的 trigger detail 改为说明 allowlist 来自内置 + 用户配置 + `FRESHFISH_ALLOW`，命令不经 shell。

- [ ] **Step 4: 运行测试**

Run: `go test ./cmd/freshfish -count=1`
Expected: PASS。

---

### Task 8: 迁移本仓治理图、工作流与确认文件

**Files:**
- Create: `.freshfish/config.json`
- Modify: `.freshfish/nodes/workflow.delivery.json`（`lock` step 改名 `verify`：`refs.pass="verify"`、`verify.pass="test"`；step 引用 `business.docs-lock`、`code.docs-lock`）
- Modify: `.freshfish/nodes/code.docs-lock.json`（`command`: `["go","run","./cmd/freshfish","verify"]`；`paths`: `cmd/freshfish/confirm.go` 替换 `cmd/freshfish/lock.go`；`tests`: `cmd/freshfish/confirm_test.go` 替换 `cmd/freshfish/lock_test.go`）
- Modify: `.freshfish/nodes/code.docs.json`（`command` 改 `docs --auto`；`paths` 已有 `cmd/freshfish/docs.go`/`sync.go`；`entry/verify` 在 Task 9 更新）
- Modify: `.freshfish/nodes/code.docs-tests.json`（`command` 改 `tests --auto`）
- Modify: `.freshfish/nodes/code.docs-refs.json`（`paths` 增加 `cmd/freshfish/markdown.go`）
- Modify: `.freshfish/nodes/code.cli.json`（`paths` 无需改，`cmd/freshfish/allow.go` 已被 `cmd/freshfish/` 覆盖；`tests` 加 `cmd/freshfish/allow_test.go`）
- Modify: `.freshfish/nodes/code.graph.json`（`tests` 加 `internal/graph/pattern_test.go`）
- Delete: `.freshfish/docs.lock.json`
- Regenerate: `.freshfish/delivery.verify.mmd`（`go run ./cmd/freshfish graph delivery.verify > .freshfish/delivery.verify.mmd.tmp && mv .freshfish/delivery.verify.mmd.tmp .freshfish/delivery.verify.mmd`）
- Modify: `eval/bench.go`（`lock` 命令项改 `verify`）

**配置内容：**

```json
{
  "docsSiteRoot": "app/docs",
  "baseRef": "origin/release"
}
```

- [ ] **Step 1: 修改节点、配置与工作流**

按 Files 列表更新；`.freshfish/config.json` 写入上述内容。确认 `.freshfish/paths.json` 无需变更（无新增路径声明，新文件落在已有目录路径下）；运行 `go run ./cmd/freshfish check` 必须退出 0。

- [ ] **Step 2: 重新生成 Mermaid 并验证**

Run: `go run ./cmd/freshfish graph delivery.verify > .freshfish/delivery.verify.mmd.tmp && mv .freshfish/delivery.verify.mmd.tmp .freshfish/delivery.verify.mmd && go test ./internal/graph ./cmd/freshfish -run 'TestStoredDeliveryDiagram|TestGraphRepository' -count=1`
Expected: PASS（`TestStoredDeliveryDiagram` 通过说明快照已更新）。

- [ ] **Step 3: 删除旧 lock 文件并检查**

Run: `rm .freshfish/docs.lock.json && ls .freshfish`
Expected: 无 `docs.lock.json`；`check` 仍通过。

（确认记录文件在 Task 9 文档与节点知识全部更新后统一生成，避免摘要反复漂移。）

---

### Task 9: 同步文档、节点知识、CI 与最终交付门禁

**Files:**
- Modify: `.freshfish/nodes/*.json`（workflow/business/module/code 的 summary/duty/boundary/entry/verify/body/tools/docs/tests 文案与命令描述，反映 v2：glob、dependsOn、module 1:N、per-code confirmations、`verify`、`--auto`、外部 allowlist、refs 配置）
- Modify: `.freshfish/confirmations/*.json`（生成 8 个 code 的确认记录）
- Modify: `README.md`、`README.zh-CN.md`、`ARCHITECTURE.md`、`AGENTS.md`、`skills/freshfish/SKILL.md`
- Modify: `app/docs/guide/commands.md`、`doc-gate.md`、`hooks.md`、`governance.md`、`index.md`、`integrate.md`（凡提到 `lock`、`docs.lock.json`、`confirm`、`_test.go` 分类、allowlist、上限的段落）
- Modify: `.github/workflows/build.yml`（Delivery verify 步骤设置 `FRESHFISH_BASE`：push 时取 `github.event.before`，若为全零 SHA 则不设置并回退 `--auto`；tag 同样处理；PR 保持显式 `BASE_SHA`）
- Modify: `eval/README.md`（bench 输出名称 `lock→verify`）

**要点：**
- 文档同步新契约：`confirm <code>...` 局部确认、`verify` 校验、`.freshfish/confirmations/<code>.json`、`dependsOn` 方向与 `impactedBy`、`changedFiles/changedDocs/changedTests`、`--auto` 解析顺序、`.freshfish/config.json` 字段与边界（ignore、docsSiteRoot、baseRef）、allowlist 来源（内置+用户配置+`FRESHFISH_ALLOW`）、`dir`/`timeout`、放宽后的上限、markdown 跳过代码围栏与站点根可配、`docs`/`tests` 键必须出现可空。
- 安全与健壮性约定更新：`trigger` 只执行仓库外授权的 allowlist 命令、不经 shell；确认记录按 code 原子写；确认记录路径从变更集与摘要排除。
- 更新节点知识：`module.docs-lock`/`code.docs-lock` 改为「按 code 确认记录与 verify」；`module.docs-refs`/`code.docs-refs` 提及 ignore/站点根/代码块；`module.cli`/`code.cli` 提及 allowlist/verify/confirm 参数；`module.graph`/`code.graph` 提及 glob/依赖/上限；`workflow.delivery` gate 文案改 verify 步。
- 所有 Markdown 链接保持可解析；新增/删除路径如涉及 `paths`/`tests` 声明按 AGENTS.md 规则重建 `paths.json`。

- [ ] **Step 1: 更新节点知识与文档**

按要点逐文件修改；不需要改代码。

- [ ] **Step 2: 重建索引与检查**

Run: `go run ./cmd/freshfish index > .freshfish/paths.json.tmp && mv .freshfish/paths.json.tmp .freshfish/paths.json && go run ./cmd/freshfish check`
Expected: 退出 0。

- [ ] **Step 3: 生成所有 code 的确认记录**

Run: `go run ./cmd/freshfish confirm code.cli code.docs code.docs-lock code.docs-refs code.docs-site code.docs-tests code.git-workflow code.graph`
Expected: `{"confirmed":[...]}` 退出 0；`.freshfish/confirmations/` 下生成 8 个文件。

- [ ] **Step 4: 全量测试与交付门禁**

Run: `go test -count=1 ./... && npm test && go run ./cmd/freshfish refs && go run ./cmd/freshfish verify && go run ./cmd/freshfish trigger delivery.verify`
Expected: 全部通过，`trigger` 输出 `"passed"`。

---

## 验收对照（Spec → Task）

| Spec 条目 | Task |
|---|---|
| glob/ignore 语法、优先级、paths.json 派生索引 | 1 |
| module 1:N、step.code、code 字段、必填 docs/tests、上限 | 2 |
| dependsOn、CodeModules、RunSpec | 3 |
| 每 code 确认记录、confirm `<code>...`、verify 替代 lock、摘要含依赖闭包 | 4 |
| changedFiles/changedDocs/changedTests/impactedBy、--auto、门禁报告 | 5 |
| refs ignore、docsSiteRoot、Markdown 代码跳过 | 6 |
| 外部 allowlist、dir/timeout、无 shell | 7 |
| 本仓节点/配置/工作流/快照迁移 | 8 |
| 文档、节点知识、CI、确认记录与交付门禁 | 9 |