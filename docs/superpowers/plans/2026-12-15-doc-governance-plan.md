# 文档同步门禁 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 AgentGuard 的治理图声明“代码 ↔ 文档”绑定，并在交付门禁中阻断代码已改而绑定文档未改的变更。

**Architecture:** 在 code 节点上增加 `docs` 路径字段作为绑定唯一来源；`index`/`check` 复用现有校验，不引入派生物；CLI 新增 `docs <base>` 子命令，用 git 变更集与治理图比对，产出结构化违规报告并按既有退出码语义返回。本仓库用三个新节点和一步编排 dogfood 该能力。

**Tech Stack:** Go 1.24+ 标准库（`os/exec`、`encoding/json`、`testing/fstest`），无新增依赖。

**Spec:** `docs/superpowers/specs/2026-12-15-doc-governance-design.md`

## Global Constraints

- Go 1.24+；不引入第三方依赖。
- `Store.FS` 只覆盖 `.agentguard/`：不检查仓库文档文件是否存在，存在性由 git 变更集隐含。
- `trigger` 执行命令不经 shell，`command` 是 argv 数组；`docs` 子命令自身执行 git 也不经 shell。
- 退出码语义：0 成功、1 阻断或未命中、2 用法/配置/执行错误。
- `paths.json` 与 `*.mmd` 是派生物，不手改；改动后用 `agentguard index` / `agentguard graph` 重新生成。
- 绑定关系只在治理图节点里声明；不在脚本或配置里另建来源；CLI 不读源码正文、不做 AST。
- `docs` 字段规则：仅 code 节点可声明；数量 ≤ 32；每项为合法 `RepoPath`、非空、节点内不重复；文档路径按精确路径匹配，不做目录通配。
- 门禁定位为交付前校验，base 是参数；本仓库用 `HEAD`，CI 自行在编排 `command` 里换目标分支。

## Review Focus

- 未跟踪的新代码文件不进 `git diff`，会绕过门禁 → Task 3 用 `git ls-files --others --exclude-standard -z` 补齐并断言退出 1。
- 文档自身改动被文件归属误判为代码变更 → Task 3 加“只改文档退出 0”的测试。
- 含空格/非 ASCII 的路径被 git 引号包裹后匹配失败 → Task 3 用 `-z` 并对含空格路径断言退出 1。
- `base` 以 `-` 开头被 git 当成选项 → Task 3 加 base 校验测试，断言退出 2。
- 非 code 节点声明 `docs` 被静默接受 → Task 1 加跨层拒绝测试。

---

### Task 1: 节点模型接受 docs 字段并校验

**Files:**
- Modify: `internal/graph/graph.go`
- Test: `internal/graph/graph_test.go`

**Interfaces:**
- Consumes: `Node`、`Node.validate()`、`RepoPath`、`maxItems`（均为现有定义）。
- Produces: `Node.Docs []string`，JSON 键 `docs`（`omitempty`）；校验规则被 `Node()`/`Build()` 复用。

- [ ] **Step 1: Write the failing tests**

Add to `internal/graph/graph_test.go`:

```go
func TestValidateDocs(t *testing.T) {
	ok := codeNode()
	ok.Docs = []string{"README.md", "docs/x.md"}
	if err := ok.validate(); err != nil {
		t.Fatalf("code docs: %v", err)
	}
	for _, tc := range []struct {
		name string
		base Node
		docs []string
		want string
	}{
		{"workflow", workflowNode(), []string{"README.md"}, "docs"},
		{"business", businessNode(), []string{"README.md"}, "docs"},
		{"module", moduleNode(), []string{"README.md"}, "docs"},
		{"empty", codeNode(), []string{""}, "path"},
		{"invalid", codeNode(), []string{"../README.md"}, "path"},
		{"duplicate", codeNode(), []string{"README.md", "README.md"}, "duplicate"},
		{"count", codeNode(), make([]string, maxItems+1), "many"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := tc.base
			x.Docs = tc.docs
			if err := x.validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %s, got %v", tc.want, err)
			}
		})
	}
}

func TestNodeDecodesDocs(t *testing.T) {
	const body = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"command":["true"],"docs":["README.md"]}`
	s := Store{FS: fstest.MapFS{"nodes/code.json": {Data: []byte(body)}}}
	n, err := s.Node("code")
	if err != nil || !reflect.DeepEqual(n.Docs, []string{"README.md"}) {
		t.Fatalf("docs: %v, %v", n.Docs, err)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/graph -run "TestValidateDocs|TestNodeDecodesDocs" -v`
Expected: FAIL, `x.Docs undefined` (字段尚未定义)。

- [ ] **Step 3: Implement the field and validation in `internal/graph/graph.go`**

In `Node`, add `Docs []string` with JSON tag `docs,omitempty`. In `validate()`, extend the existing count check to include docs, reject docs on non-code kinds with an error containing `docs`, and for code nodes reject an empty or `!RepoPath` entry with an error containing `path` and a duplicate entry with an error containing `duplicate`. Keep knowledge-field validation unchanged.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./internal/graph -run "TestValidateDocs|TestNodeDecodesDocs" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/graph/graph.go internal/graph/graph_test.go
git commit -m "feat: validate doc bindings on code nodes"
```

### Task 2: 图查询暴露 DocBindings

**Files:**
- Create: `internal/graph/docs.go`
- Test: `internal/graph/graph_test.go`

**Interfaces:**
- Consumes: `Store`、`Node.Docs`（Task 1）。
- Produces: `func (s Store) DocBindings() (map[string][]string, error)`，返回 `codeID → []docPath`，只包含声明了 docs 的 code 节点。

- [ ] **Step 1: Write the failing test**

Add to `internal/graph/graph_test.go`:

```go
func TestDocBindings(t *testing.T) {
	const codeWithDocs = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"command":["true"],"docs":["README.md","docs/x.md"]}`
	const codeWithoutDocs = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["bin/"],"command":["true"]}`
	s := Store{FS: fstest.MapFS{
		"nodes/code.json":  {Data: []byte(codeWithDocs)},
		"nodes/code2.json": {Data: []byte(codeWithoutDocs)},
	}}
	got, err := s.DocBindings()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"code": {"README.md", "docs/x.md"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/graph -run TestDocBindings -v`
Expected: FAIL, `s.DocBindings undefined`。

- [ ] **Step 3: Implement `Store.DocBindings` in `internal/graph/docs.go`**

Read `nodes/` via `fs.ReadDir`, skip directories and non-`.json` files, call `s.Node(id)` for each entry (so validation applies), and collect `n.Docs` for nodes whose `Kind == "code"` and have a non-empty `Docs`. Never read repository files or invoke git.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/graph -run TestDocBindings -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/graph/docs.go internal/graph/graph_test.go
git commit -m "feat: expose doc bindings from graph store"
```

### Task 3: CLI docs 子命令

**Files:**
- Create: `cmd/agentguard/docs.go`
- Modify: `cmd/agentguard/main.go`
- Test: `cmd/agentguard/main_test.go`

**Interfaces:**
- Consumes: `graph.Store`、`Index.Locate`、`Store.DocBindings`（Task 2）、`graph.RepoPath`。
- Produces: `func runDocs(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string) int`; report types `docReport{Base string, Changed int, Violations []docViolation}` and `docViolation{Code string, Docs []string}`.

- [ ] **Step 1: Extend the test fixture and write failing tests**

In `newGraph` in `cmd/agentguard/main_test.go`, change the `code.ok.json` body to include `"docs":["docs/ok.md"]`. Add:

```go
func TestDocsUsage(t *testing.T) {
	for _, args := range [][]string{{"docs"}, {"docs", "HEAD", "extra"}} {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "usage") {
			t.Fatalf("%v: %d, %q", args, code, stderr.String())
		}
	}
}

func TestDocsRejectsOptionBase(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	if code := run([]string{"docs", "-x"}, &out, &stderr); code != 2 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
}
```

Add helper and tests (git must be on PATH; skip with `t.Skip` if `exec.LookPath("git")` fails):

```go
func newGitGraph(t *testing.T) {
	t.Helper()
	newGraph(t)
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "t@example.com"},
		{"config", "user.name", "t"},
		{"add", "-A"},
		{"commit", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

func TestDocsExitCodes(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for _, tc := range []struct {
		name  string
		files []string
		want  int
		out   string
	}{
		{"untracked", []string{"cmd/ok/new.go"}, 1, `"code":"code.ok"`},
		{"synced", []string{"cmd/ok/new.go", "docs/ok.md"}, 0, `"changed"`},
		{"doc-only", []string{"docs/ok.md"}, 0, `"violations":[]`},
		{"space-path", []string{"cmd/ok/sp ace/new.go"}, 1, `"docs":["docs/ok.md"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newGitGraph(t)
			for _, name := range tc.files {
				p := name
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var out, stderr bytes.Buffer
			if code := run([]string{"docs", "HEAD"}, &out, &stderr); code != tc.want || !strings.Contains(out.String(), tc.out) {
				t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./cmd/agentguard -run "TestDocs" -v`
Expected: FAIL, `run` 不接受 `docs` 命令，退出 2。

- [ ] **Step 3: Implement `runDocs` in `cmd/agentguard/docs.go`**

Define `docViolation` and `docReport` with the exact JSON tags from the Interfaces block. Signature: `runDocs(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string) int`. Algorithm: reject an empty or `-`-prefixed base (stderr message, return 2); run `git -c core.quotePath=false diff --name-only -z <base>` and `git ls-files --others --exclude-standard -z` with `exec.CommandContext`, capturing stdout into a buffer and forwarding stderr; split both outputs on `\x00`, drop empty items, and merge into a changed-path set; load `s.Index()` and `s.DocBindings()`; build a set of all declared doc paths; for each changed path not in that set, use `Index.Locate` and if the located code node declares docs with no member in the changed set, record a violation keyed by code ID; encode a `docReport` with a non-nil empty `Violations` slice; print one readable violation line per code ID to stderr; return 1 when violations exist, else 0. Any git/graph error returns 2 with the error on stderr.

- [ ] **Step 4: Wire the command into `cmd/agentguard/main.go`**

Append ` | docs <base>` to `usage`; add `"docs": 2` to the `arity` map; add a `case "docs"` that creates a `signal.NotifyContext`, then sets `code = runDocs(ctx, s, stdout, stderr, args[1])`.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./cmd/agentguard -run "TestDocs" -v`
Expected: PASS.

- [ ] **Step 6: Run the full suite**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add cmd/agentguard/docs.go cmd/agentguard/main.go cmd/agentguard/main_test.go
git commit -m "feat: add docs sync gate command"
```

### Task 4: 同步仓库文档与技能说明

**Files:**
- Modify: `README.md`
- Modify: `skills/agentguard/SKILL.md`
- Modify: `AGENTS.md`

**Interfaces:**
- Consumes: `docs` 字段与 `agentguard docs <base>` 行为（Tasks 1–3）。
- Produces: 无代码接口；这些文件是 code 节点声明的绑定文档。

- [ ] **Step 1: Update `README.md`**

Add `docs <base>` to the command list in “从路径或事件进入” and add a short “文档同步门禁” section covering: the `docs` field on code nodes, the command, its three exit codes, and that CI replaces `HEAD` with its target branch. Do not restate the graph internals.

- [ ] **Step 2: Update `skills/agentguard/SKILL.md`**

Add `docs <base>` to the usage line; add a fixed-order step to run `agentguard docs <base>` before `trigger`; add a maintenance bullet that changing a module’s docs bindings means editing its code node’s `docs`; add a common-error row for “代码已改、文档未改 → docs 退出 1”.

- [ ] **Step 3: Update `AGENTS.md`**

Add one line: after changing code, sync the docs named by the owning code node’s `docs` field and self-check with `go run ./cmd/agentguard docs HEAD` before delivery.

- [ ] **Step 4: Verify the gate is green on the repo**

Run: `go run ./cmd/agentguard docs HEAD`
Expected: exit 0 (code changes in Tasks 1–3 are accompanied by these doc edits).

- [ ] **Step 5: Commit**

```bash
git add README.md skills/agentguard/SKILL.md AGENTS.md
git commit -m "docs: document the doc sync gate"
```

### Task 5: 本仓库 dogfood 接入 delivery 编排

**Files:**
- Modify: `.agentguard/nodes/code.graph.json`
- Modify: `.agentguard/nodes/code.cli.json`
- Modify: `.agentguard/nodes/workflow.delivery.json`
- Create: `.agentguard/nodes/code.docs.json`
- Create: `.agentguard/nodes/module.docs.json`
- Create: `.agentguard/nodes/business.docs-sync.json`
- Regenerate: `.agentguard/paths.json`、`.agentguard/delivery.verify.mmd`

**Interfaces:**
- Consumes: `Node.Docs` (Task 1); `agentguard docs HEAD` command (Task 3).
- Produces: nodes `code.docs`, `module.docs`, `business.docs-sync`; workflow step `docs` between `validate` and `test`.

- [ ] **Step 1: Add docs bindings to existing code nodes**

Add `"docs":["README.md","AGENTS.md","skills/agentguard/SKILL.md"]` to `code.graph.json` and to `code.cli.json`; add `"docs":["README.md","skills/agentguard/SKILL.md"]` to `code.docs.json` in the next step.

- [ ] **Step 2: Create the three new nodes**

```json
// .agentguard/nodes/code.docs.json
{"kind":"code","summary":"文档同步门禁的实现与子命令。","entry":"internal/graph/docs.go 提供 DocBindings；cmd/agentguard/docs.go 实现 git 变更集与违规判定；测试在同目录 _test.go。","verify":"go test ./... 覆盖 docs 字段校验、DocBindings 与 docs 子命令退出码；agentguard check 校验图定义与索引。","tools":["go test ./...","go vet ./...","go run ./cmd/agentguard docs HEAD"],"paths":["internal/graph/docs.go","cmd/agentguard/docs.go"],"command":["go","run","./cmd/agentguard","docs","HEAD"],"docs":["README.md","skills/agentguard/SKILL.md"]}
// .agentguard/nodes/module.docs.json
{"kind":"module","summary":"声明文档同步门禁并交付执行入口；不读取源码。","duty":"把文档同步门禁作为独立交付步骤接入编排，声明 code.docs 的职责边界。","boundary":"不实现 git 读取与违规判定，不决定文档内容，不读源码；产物由 code.docs 提供。","refs":["code.docs"]}
// .agentguard/nodes/business.docs-sync.json
{"kind":"business","summary":"确认代码变更时绑定文档同步更新，否则阻断交付。","goal":"代码变更而绑定文档未变更时阻断，文档单独变更不误报。","accept":"agentguard docs HEAD 退出码 0 即通过；退出码 1 列出需同步的代码节点与文档，任一存在即阻断。","refs":["module.docs"]}
```

- [ ] **Step 3: Insert the workflow step**

In `workflow.delivery.json`, set `summary` to “交付前验证治理图、文档同步与 CLI 行为；全部通过才允许继续。”, set `gate` to “passed 表示图定义、索引、文档同步与回归全部成立才可交付；blocked 表示某一步失败，读该步 stderr 修复后重跑，不绕过门禁、不代发。”, and use `steps` with `validate` → pass `docs` / fail `blocked`, `docs` → pass `test` / fail `blocked`, `test` → pass `passed` / fail `blocked`. Keep `start` as `validate`.

- [ ] **Step 4: Regenerate derived artifacts**

```bash
go run ./cmd/agentguard index > .agentguard/paths.json.tmp && mv .agentguard/paths.json.tmp .agentguard/paths.json
go run ./cmd/agentguard graph delivery.verify > .agentguard/delivery.verify.mmd.tmp && mv .agentguard/delivery.verify.mmd.tmp .agentguard/delivery.verify.mmd
```

- [ ] **Step 5: Verify the graph and the snapshot**

Run: `go run ./cmd/agentguard check` then `go test ./cmd/agentguard -run TestStoredDeliveryDiagram -v`
Expected: `check` exit 0; snapshot test PASS.

- [ ] **Step 6: Verify the delivery gate**

Run: `go run ./cmd/agentguard trigger delivery.verify`
Expected: exit 0 with `"passed"` in stdout. If blocked, read the failing step’s stderr, fix the cause, and rerun without bypassing the gate.

- [ ] **Step 7: Commit**

```bash
git add .agentguard/
git commit -m "feat: wire doc sync gate into delivery workflow"
```
