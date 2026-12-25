package graph

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// mustLocator compiles an index into a Locator or fails the test.
func mustLocator(t *testing.T, idx Index) *Locator {
	t.Helper()
	loc, err := NewLocator(idx)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// def builds a node definition carrying the knowledge fields its kind requires.
func def(kind, summary, extra string) *fstest.MapFile {
	knowledge := map[string]string{
		"workflow": `"trigger":"on verify","gate":"pass or block"`,
		"business": `"goal":"reach the goal","accept":"goal reached"`,
		"module":   `"duty":"owns it","boundary":"nothing else"`,
		"code":     `"entry":"start here","verify":"command passes"`,
		"doc":      `"owner":"maintainer","review":"review when code changes"`,
	}[kind]
	body := `{"kind":"` + kind + `","summary":"` + summary + `",` + knowledge
	// code 节点必须显式出现 docs/tests 两个键；需要缺键的用例直接写原始 JSON。
	if kind == "code" {
		if !strings.Contains(extra, `"docs"`) {
			body += `,"docs":[]`
		}
		if !strings.Contains(extra, `"tests"`) {
			body += `,"tests":[]`
		}
	}
	if extra != "" {
		body += "," + extra
	}
	return &fstest.MapFile{Data: []byte(body + "}")}
}

func TestFlow(t *testing.T) {
	f := fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["src/"],"command":["go","test"]`),
	}
	s := Store{FS: f}
	idx, e := s.Build()
	if e != nil {
		t.Fatal(e)
	}
	loc := mustLocator(t, idx)
	m, ok := loc.Locate("src/new.go")
	if !ok || m.Code != "code" || m.Module != "mod" {
		t.Fatal(m, ok)
	}
	if _, ok := loc.Locate("srcx/new.go"); ok {
		t.Fatal("prefix collision")
	}
	delete(f, "nodes/mod.json")
	if _, e = s.Node("flow"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Build(); e == nil {
		t.Fatal("accepted missing module")
	}
	f["nodes/mod.json"] = def("module", "runs tests", `"refs":["code"]`)
	result, e := s.Trigger(context.Background(), "verify", func(context.Context, RunSpec) (bool, error) { return false, nil })
	if e != nil || result != "blocked" {
		t.Fatal(result, e)
	}
}

func TestTriggerSkipsUnreachedBranch(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"first","steps":{"first":{"business":"verify","code":"code","pass":"passed","fail":"recovery"},"recovery":{"business":"missing","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "verify", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test", `"paths":["src/"],"command":["test"]`),
	}}
	result, err := s.Trigger(context.Background(), "verify", func(context.Context, RunSpec) (bool, error) { return true, nil })
	if err != nil || result != "passed" {
		t.Fatalf("%q: %v", result, err)
	}
	if _, err := s.Build(); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected missing node: %v", err)
	}
	if diagram, err := s.Mermaid("verify"); err != nil || !strings.Contains(diagram, "recovery: missing") {
		t.Fatalf("%q: %v", diagram, err)
	}
}

func TestLocatePrefersExactThenDeepestDirectory(t *testing.T) {
	loc := mustLocator(t, Index{"src/": {Code: "root"}, "src/lib/": {Code: "lib"}, "src/lib/main.go": {Code: "main"}})
	for path, want := range map[string]string{"src/lib/main.go": "main", "src/lib/new.go": "lib", "src/library/a.go": "root"} {
		if m, ok := loc.Locate(path); !ok || m.Code != want {
			t.Errorf("%s: %v, %v", path, m, ok)
		}
	}
}

func TestBuildRejectsDuplicatePath(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["src/lib"],"command":["go","test"]`),
		"nodes/mod2.json":   def("module", "runs lint", `"refs":["code2"]`),
		"nodes/code2.json":  def("code", "lint entry", `"paths":["src/lib/"],"command":["go","vet"]`),
	}}
	_, err := s.Build()
	if err == nil || !strings.Contains(err.Error(), `"src/lib"`) || !strings.Contains(err.Error(), "claimed by") {
		t.Fatalf("expected duplicate path error, got %v", err)
	}
}

// 并发读取节点时，多个非法节点必须按 ID 顺序报告第一个错误。
func TestBuildReportsFirstInvalidNodeDeterministically(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test", `"paths":["src/"],"command":["true"]`),
		"nodes/a-bad.json":  {Data: []byte(`{"kind":"module","summary":"s","refs":["code"]}`)},
		"nodes/b-bad.json":  {Data: []byte(`{"kind":"business","summary":"s","goal":"g"}`)},
	}}
	_, err := s.Build()
	if err == nil || !strings.Contains(err.Error(), "a-bad.json") {
		t.Fatalf("want first invalid node, got %v", err)
	}
}

func TestBuildRejectsSharedCode(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/mod2.json":   def("module", "runs lint", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["src/"],"command":["go","test"]`),
	}}
	_, err := s.Build()
	if err == nil || !strings.Contains(err.Error(), "already owned") {
		t.Fatalf("expected shared code error, got %v", err)
	}
}

func TestIndexWithoutNodeDefinitions(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"paths.json": {Data: []byte(`{"src/":{"code":"code","module":"mod","business":["verify"]},"src/main.go":{"code":"entry","module":"mod","business":["verify"]}}`)},
	}}
	idx, err := s.Index()
	if err != nil {
		t.Fatal(err)
	}
	loc := mustLocator(t, idx)
	for path, want := range map[string]string{"src/main.go": "entry", "src/new.go": "code"} {
		if m, ok := loc.Locate(path); !ok || m.Code != want {
			t.Errorf("%s: %v, %v", path, m, ok)
		}
	}
	if _, err := s.Build(); err == nil || !strings.Contains(err.Error(), "nodes") {
		t.Fatalf("expected missing node definitions error, got %v", err)
	}
}

func TestMermaidIsDeterministic(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":     {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json": def("workflow", "verify", `"start":"first","steps":{"first":{"business":"verify","code":"c","pass":"passed","fail":"recover"},"recover":{"business":"retry","code":"c","pass":"passed","fail":"blocked"}}`),
	}}
	first, err := s.Mermaid("verify")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Mermaid("verify")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("nondeterministic mermaid:\n%s\n---\n%s", first, second)
	}
	for _, want := range []string{`first: verify`, `recover: retry`, "-->|pass| passed", "-->|fail| step1", "-->|fail| blocked"} {
		if !strings.Contains(first, want) {
			t.Errorf("mermaid missing %q:\n%s", want, first)
		}
	}
}

func workflowNode() Node {
	return Node{Kind: "workflow", Summary: "verify", Trigger: "on delivery", Gate: "pass or block", Start: "s",
		Steps: map[string]Step{"s": {Business: "b", Pass: "passed", Fail: "blocked"}}}
}

func businessNode() Node {
	return Node{Kind: "business", Summary: "goal", Goal: "reach it", Accept: "reached", Refs: []string{"m"}}
}

func moduleNode() Node {
	return Node{Kind: "module", Summary: "duty", Duty: "owns it", Boundary: "not that", Refs: []string{"c"}}
}

func codeNode() Node {
	return Node{Kind: "code", Summary: "entry", Entry: "start here", Verify: "passes", Paths: []string{"src/"}, Command: []string{"true"},
		id: "code", docsPresent: true, testsPresent: true}
}

func docNode() Node {
	return Node{Kind: "doc", Summary: "docs", Owner: "maintainer", Review: "review when code changes", Paths: []string{"README.md"}, Refs: []string{"code"}}
}

func TestValidateDocNode(t *testing.T) {
	ok := docNode()
	if err := ok.validate(); err != nil {
		t.Fatalf("doc node: %v", err)
	}
	ok.Owner = "Freshfish 维护者"
	if err := ok.validate(); err != nil {
		t.Fatalf("localized owner: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*Node)
		want   string
	}{
		{"owner", func(n *Node) { n.Owner = "" }, "owner"},
		{"review", func(n *Node) { n.Review = "" }, "review"},
		{"paths", func(n *Node) { n.Paths = nil }, "paths"},
		{"refs", func(n *Node) { n.Refs = nil }, "refs"},
		{"command", func(n *Node) { n.Command = []string{"true"} }, "doc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := docNode()
			tc.mutate(&n)
			if err := n.validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %s error, got %v", tc.want, err)
			}
		})
	}
}

func TestBuildAttachesDocNodes(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["src/"],"command":["go","test"]`),
		"nodes/docs.json":   def("doc", "docs for src", `"paths":["src/README.md"],"refs":["code"]`),
	}}
	idx, err := s.Build()
	if err != nil {
		t.Fatal(err)
	}
	loc := mustLocator(t, idx)
	m, ok := loc.Locate("src/README.md")
	if !ok || !reflect.DeepEqual(m.Docs, []string{"docs"}) {
		t.Fatalf("docs: %v, %v", m, ok)
	}
	bad := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["src/"],"command":["go","test"]`),
		"nodes/docs.json":   def("doc", "docs for src", `"paths":["src/README.md"],"refs":["mod"]`),
	}}
	if _, err := bad.Build(); err == nil || !strings.Contains(err.Error(), "expected code") {
		t.Fatalf("want expected code error, got %v", err)
	}
}

func TestValidateTools(t *testing.T) {
	n := codeNode()
	n.Tools = []string{"go test ./...", "golangci-lint run"}
	if err := n.validate(); err != nil {
		t.Fatalf("code tools: %v", err)
	}
	for _, tc := range []struct {
		name   string
		base   Node
		mutate func(*Node)
		want   string
	}{
		{"workflow", workflowNode(), func(n *Node) { n.Tools = []string{"x"} }, "tools"},
		{"business", businessNode(), func(n *Node) { n.Tools = []string{"x"} }, "tools"},
		{"module", moduleNode(), func(n *Node) { n.Tools = []string{"x"} }, "tools"},
		{"empty", codeNode(), func(n *Node) { n.Tools = []string{" "} }, "tool"},
		{"count", codeNode(), func(n *Node) { n.Tools = make([]string, maxTools+1) }, "too many tools"},
		{"length", codeNode(), func(n *Node) { n.Tools = []string{strings.Repeat("x", maxTool+1)} }, "exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := tc.base
			tc.mutate(&x)
			if err := x.validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %s error, got %v", tc.want, err)
			}
		})
	}
}

func TestValidateAcceptsLayerKnowledge(t *testing.T) {
	for _, n := range []Node{workflowNode(), businessNode(), moduleNode(), codeNode()} {
		if err := n.validate(); err != nil {
			t.Errorf("%s: %v", n.Kind, err)
		}
	}
}

func TestValidateRejectsMissingKnowledge(t *testing.T) {
	for _, tc := range []struct {
		name string
		base Node
		drop func(*Node)
		want string
	}{
		{"workflow trigger", workflowNode(), func(n *Node) { n.Trigger = "" }, "trigger"},
		{"workflow gate", workflowNode(), func(n *Node) { n.Gate = "  " }, "gate"},
		{"business goal", businessNode(), func(n *Node) { n.Goal = "" }, "goal"},
		{"business accept", businessNode(), func(n *Node) { n.Accept = "" }, "accept"},
		{"module duty", moduleNode(), func(n *Node) { n.Duty = "" }, "duty"},
		{"module boundary", moduleNode(), func(n *Node) { n.Boundary = "" }, "boundary"},
		{"code entry", codeNode(), func(n *Node) { n.Entry = "" }, "entry"},
		{"code verify", codeNode(), func(n *Node) { n.Verify = "" }, "verify"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := tc.base
			tc.drop(&n)
			if err := n.validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %s error, got %v", tc.want, err)
			}
		})
	}
}

func TestValidateRejectsForeignKnowledge(t *testing.T) {
	n := moduleNode()
	n.Goal = "someone else's goal"
	if err := n.validate(); err == nil || !strings.Contains(err.Error(), "goal") {
		t.Fatalf("want foreign knowledge error, got %v", err)
	}
}

func TestValidateCapsKnowledge(t *testing.T) {
	n := moduleNode()
	n.Body = strings.Repeat("b", maxBody)
	if err := n.validate(); err != nil {
		t.Fatalf("body at limit: %v", err)
	}
	n.Body = strings.Repeat("b", maxBody+1)
	if err := n.validate(); err == nil || !strings.Contains(err.Error(), "body") {
		t.Fatalf("want body error, got %v", err)
	}
	n = moduleNode()
	n.Duty = strings.Repeat("d", maxKnowledge+1)
	if err := n.validate(); err == nil || !strings.Contains(err.Error(), "duty") {
		t.Fatalf("want duty error, got %v", err)
	}
}

// 字段注册守卫：Node 的每个知识字段必须且只能被 layers 声明一次，
// json tag 名就是 layers 里的名字。任一边漂移都会让知识校验静默失效。
func TestKnowledgeFieldsMatchLayers(t *testing.T) {
	infra := map[string]bool{"kind": true, "summary": true, "body": true, "start": true, "dir": true, "timeout": true}
	typ := reflect.TypeOf(Node{})
	fields := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.PkgPath != "" {
			continue // unexported presence/id fields carry no JSON tag
		}
		if f.Type.Kind() != reflect.String {
			continue
		}
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if infra[name] {
			continue
		}
		if fields[name] {
			t.Errorf("duplicate json field %q in Node", name)
		}
		fields[name] = true
	}
	declared := map[string]string{}
	for _, l := range layers {
		for _, f := range l.fields {
			if prior, ok := declared[f]; ok {
				t.Errorf("%q declared by both %s and %s", f, prior, l.kind)
			}
			declared[f] = l.kind
			if !fields[f] {
				t.Errorf("%q declared by %s but absent from Node", f, l.kind)
			}
			delete(fields, f)
		}
	}
	for f := range fields {
		t.Errorf("Node field %q is not registered in layers", f)
	}
}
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

// 新增工具目录（如 eval/）必须能被目录前缀归属，否则 refs 会报无主路径。
func TestBuildOwnsNewDirectoryPrefix(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["eval/"],"command":["go","test"]`),
	}}
	idx, err := s.Build()
	if err != nil {
		t.Fatal(err)
	}
	loc := mustLocator(t, idx)
	m, ok := loc.Locate("eval/bench.go")
	if !ok || m.Code != "code" || m.Module != "mod" {
		t.Fatalf("new directory prefix: %v, %v", m, ok)
	}
}

func TestNodeDecodesDocs(t *testing.T) {
	const body = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"command":["true"],"docs":["README.md"],"tests":[]}`
	s := Store{FS: fstest.MapFS{"nodes/code.json": {Data: []byte(body)}}}
	n, err := s.Node("code")
	if err != nil || !reflect.DeepEqual(n.Docs, []string{"README.md"}) {
		t.Fatalf("docs: %v, %v", n.Docs, err)
	}
}
func TestDocBindings(t *testing.T) {
	const codeWithDocs = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"command":["true"],"docs":["README.md","docs/x.md"],"tests":[]}`
	const codeWithoutDocs = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["bin/"],"command":["true"],"docs":[],"tests":[]}`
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

func TestValidateTests(t *testing.T) {
	ok := codeNode()
	ok.Tests = []string{"src/x_test.go", "src/y_test.go"}
	if err := ok.validate(); err != nil {
		t.Fatalf("code tests: %v", err)
	}
	for _, tc := range []struct {
		name  string
		base  Node
		tests []string
		want  string
	}{
		{"workflow", workflowNode(), []string{"src/x_test.go"}, "tests"},
		{"business", businessNode(), []string{"src/x_test.go"}, "tests"},
		{"module", moduleNode(), []string{"src/x_test.go"}, "tests"},
		{"doc", docNode(), []string{"src/x_test.go"}, "tests"},
		{"empty", codeNode(), []string{""}, "path"},
		{"invalid", codeNode(), []string{"../x_test.go"}, "path"},
		{"duplicate", codeNode(), []string{"x_test.go", "x_test.go"}, "duplicate"},
		{"count", codeNode(), make([]string, maxItems+1), "many"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := tc.base
			x.Tests = tc.tests
			if err := x.validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %s, got %v", tc.want, err)
			}
		})
	}
}

func TestTestBindings(t *testing.T) {
	const codeWithTests = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"command":["true"],"docs":[],"tests":["src/x_test.go"]}`
	const codeWithoutTests = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["bin/"],"command":["true"],"docs":[],"tests":[]}`
	s := Store{FS: fstest.MapFS{
		"nodes/code.json":  {Data: []byte(codeWithTests)},
		"nodes/code2.json": {Data: []byte(codeWithoutTests)},
	}}
	got, err := s.TestBindings()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"code": {"src/x_test.go"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMatchBusinessOmitEmpty(t *testing.T) {
	b, err := json.Marshal(Match{Code: "code", Module: "mod"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"business"`) {
		t.Fatalf("empty business must be omitted: %s", b)
	}
}

func TestLocatorBareLiteralIsExactFile(t *testing.T) {
	// A literal key without a trailing slash is an exact file path, not a
	// directory prefix; directories must be declared with a trailing slash.
	loc := mustLocator(t, Index{"src": {Code: "bare"}})
	if m, ok := loc.Locate("src"); !ok || m.Code != "bare" {
		t.Fatalf("exact file must match itself: %v, %v", m, ok)
	}
	if _, ok := loc.Locate("src/foo.go"); ok {
		t.Fatal("bare literal path must not own descendants")
	}
}

func TestBuildBusinessSlicesAreIndependent(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["a/","b/"],"command":["go","test"]`),
	}}
	idx, err := s.Build()
	if err != nil {
		t.Fatal(err)
	}
	a, b := idx["a/"], idx["b/"]
	if len(a.Business) != 1 || len(b.Business) != 1 {
		t.Fatalf("business refs: %v, %v", a, b)
	}
	a.Business[0] = "changed"
	if b.Business[0] == "changed" {
		t.Fatalf("business slices aliased across matches: a=%v b=%v", a.Business, b.Business)
	}
}

func TestBuildDocNodeDeduplicatedPerOwner(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["src/"],"command":["go","test"]`),
		"nodes/docs.json":   def("doc", "docs for src", `"paths":["src/README.md","src/CHANGELOG.md"],"refs":["code"]`),
	}}
	idx, err := s.Build()
	if err != nil {
		t.Fatal(err)
	}
	if m := idx["src/"]; !reflect.DeepEqual(m.Docs, []string{"docs"}) {
		t.Fatalf("doc id must appear once per owner: %v", m.Docs)
	}
}

func TestReadRejectsTrailingData(t *testing.T) {
	s := Store{FS: fstest.MapFS{"nodes/code.json": {Data: []byte(`{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"command":["true"]} trailing`)}}}
	if _, err := s.Node("code"); err == nil {
		t.Fatal("accepted trailing data after JSON value")
	}
}

func TestBindingsReturnsDocsAndTestsInOneWalk(t *testing.T) {
	const codeWithBoth = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"command":["true"],"docs":["README.md"],"tests":["src/x_test.go"]}`
	const codeWithoutBoth = `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["bin/"],"command":["true"],"docs":[],"tests":[]}`
	s := Store{FS: fstest.MapFS{
		"nodes/code.json":  {Data: []byte(codeWithBoth)},
		"nodes/code2.json": {Data: []byte(codeWithoutBoth)},
	}}
	docs, tests, err := s.Bindings()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(docs, map[string][]string{"code": {"README.md"}}) {
		t.Fatalf("docs: %v", docs)
	}
	if !reflect.DeepEqual(tests, map[string][]string{"code": {"src/x_test.go"}}) {
		t.Fatalf("tests: %v", tests)
	}
}

type readCountingFS struct {
	fs.FS
	reads map[string]int
}

func (c *readCountingFS) ReadFile(name string) ([]byte, error) {
	c.reads[name]++
	return fs.ReadFile(c.FS, name)
}

func TestTriggerResolvesEachNodeOnce(t *testing.T) {
	counting := &readCountingFS{FS: fstest.MapFS{
		"events.json":     {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json": def("workflow", "verify", `"start":"s1","steps":{"s1":{"business":"b","code":"c","pass":"s2","fail":"blocked"},"s2":{"business":"b","code":"c","pass":"passed","fail":"blocked"}}`),
		"nodes/b.json":    def("business", "verify", `"refs":["m"]`),
		"nodes/m.json":    def("module", "verify", `"refs":["c"]`),
		"nodes/c.json":    def("code", "verify", `"paths":["src/"],"command":["true"]`),
	}, reads: map[string]int{}}
	s := Store{FS: counting}
	result, err := s.Trigger(context.Background(), "verify", func(context.Context, RunSpec) (bool, error) { return true, nil })
	if err != nil || result != "passed" {
		t.Fatalf("%q: %v", result, err)
	}
	for _, name := range []string{"nodes/b.json", "nodes/m.json", "nodes/c.json"} {
		if got := counting.reads[name]; got != 1 {
			t.Errorf("%s read %d times, want 1", name, got)
		}
	}
}

func TestBuildAttachesDocToDirectoryPrefix(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs", `"refs":["code"]`),
		"nodes/code.json":   def("code", "entry", `"paths":["src/"],"command":["go","test"]`),
		"nodes/docs.json":   def("doc", "docs for src", `"paths":["src/README.md"],"refs":["code"]`),
	}}
	idx, err := s.Build()
	if err != nil {
		t.Fatal(err)
	}
	loc := mustLocator(t, idx)
	m, ok := loc.Locate("src/README.md")
	if !ok || len(m.Docs) != 1 || m.Docs[0] != "docs" {
		t.Fatalf("directory prefix should own doc: %v, %v", m, ok)
	}
}

func TestBuildRejectsDocPathWithoutCodeOwner(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs", `"refs":["code"]`),
		"nodes/code.json":   def("code", "entry", `"paths":["src"],"command":["go","test"]`),
		"nodes/docs.json":   def("doc", "docs for src", `"paths":["src/README.md"],"refs":["code"]`),
	}}
	_, err := s.Build()
	if err == nil || !strings.Contains(err.Error(), `doc path "src/README.md" has no code owner`) {
		t.Fatalf("want no code owner error, got %v", err)
	}
}

func TestBuildDocPathMatchesGlobOwner(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","code":"code","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs", `"refs":["code"]`),
		"nodes/code.json":   def("code", "entry", `"paths":["docs/**"],"command":["go","test"]`),
		"nodes/docs.json":   def("doc", "docs for glob", `"paths":["docs/guide/x.md"],"refs":["code"]`),
	}}
	idx, err := s.Build()
	if err != nil {
		t.Fatal(err)
	}
	loc := mustLocator(t, idx)
	key, m, ok := loc.LocateKey("docs/guide/x.md")
	if !ok || key != "docs/**" {
		t.Fatalf("glob owner key = %q, %v, %v", key, m, ok)
	}
	if !slices.Contains(m.Docs, "docs") {
		t.Fatalf("glob owner match must carry doc id: %+v", m)
	}
}

func TestTriggerSixStepChain(t *testing.T) {
	steps := []string{"validate", "docs", "tests", "refs", "lock", "test"}
	var chain string
	for i, name := range steps {
		pass := "passed"
		if i+1 < len(steps) {
			pass = steps[i+1]
		}
		chain += `"` + name + `":{"business":"b` + string(rune('a'+i)) + `","code":"c` + string(rune('a'+i)) + `","pass":"` + pass + `","fail":"blocked"},`
	}
	f := fstest.MapFS{
		"events.json":     {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json": def("workflow", "six steps", `"start":"validate","steps":{`+chain[:len(chain)-1]+`}`),
	}
	for i := range steps {
		id := string(rune('a' + i))
		f["nodes/b"+id+".json"] = def("business", "business "+id, `"refs":["m`+id+`"]`)
		f["nodes/m"+id+".json"] = def("module", "module "+id, `"refs":["c`+id+`"]`)
		f["nodes/c"+id+".json"] = def("code", "code "+id, `"paths":["src/`+id+`"],"command":["step-`+steps[i]+`"]`)
	}
	s := Store{FS: f}
	var seen []string
	result, err := s.Trigger(context.Background(), "verify", func(_ context.Context, spec RunSpec) (bool, error) {
		seen = append(seen, spec.Argv[0])
		return true, nil
	})
	if err != nil || result != "passed" {
		t.Fatalf("%q: %v", result, err)
	}
	want := make([]string, len(steps))
	for i, s := range steps {
		want[i] = "step-" + s
	}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("execution order %v, want %v", seen, want)
	}
}

func TestDependsAndCodeModules(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"nodes/m1.json": def("module", "m1", `"refs":["a","b"]`),
		"nodes/m2.json": def("module", "m2", `"refs":["c"]`),
		"nodes/a.json":  def("code", "a", `"paths":["src/a/"],"dependsOn":[]`),
		"nodes/b.json":  def("code", "b", `"paths":["src/b/"],"dependsOn":["a"]`),
		"nodes/c.json":  def("code", "c", `"paths":["src/c/"]`),
	}}
	depends, err := s.Depends()
	if err != nil {
		t.Fatal(err)
	}
	if len(depends) != 1 || !slices.Equal(depends["b"], []string{"a"}) {
		t.Fatalf("depends = %v, want only b:[a]", depends)
	}
	// The returned slice must be a copy: mutating it must not affect later reads.
	depends["b"][0] = "changed"
	again, err := s.Depends()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again["b"], []string{"a"}) {
		t.Fatalf("Depends returned mutable internal slice: %v", again["b"])
	}

	modules, err := s.CodeModules()
	if err != nil {
		t.Fatal(err)
	}
	wantModules := map[string]string{"a": "m1", "b": "m1", "c": "m2"}
	if !reflect.DeepEqual(modules, wantModules) {
		t.Fatalf("CodeModules = %v, want %v", modules, wantModules)
	}
}

func TestTriggerPassesRunSpec(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":     {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json": def("workflow", "verify", `"start":"run","steps":{"run":{"business":"b","code":"c","pass":"passed","fail":"blocked"}}`),
		"nodes/b.json":    def("business", "verify", `"refs":["m"]`),
		"nodes/m.json":    def("module", "verify", `"refs":["c"]`),
		"nodes/c.json":    def("code", "test", `"paths":["src/"],"command":["go","test","-run","X"],"dir":"cmd/ok","timeout":"2m"`),
	}}
	var got RunSpec
	result, err := s.Trigger(context.Background(), "verify", func(_ context.Context, spec RunSpec) (bool, error) {
		got = spec
		return true, nil
	})
	if err != nil || result != "passed" {
		t.Fatalf("result=%q err=%v", result, err)
	}
	if got.Step != "run" {
		t.Errorf("Step = %q, want run", got.Step)
	}
	if want := []string{"go", "test", "-run", "X"}; !slices.Equal(got.Argv, want) {
		t.Errorf("Argv = %v, want %v", got.Argv, want)
	}
	if got.Dir != "cmd/ok" {
		t.Errorf("Dir = %q, want cmd/ok", got.Dir)
	}
	if got.Timeout != 2*time.Minute {
		t.Errorf("Timeout = %v, want 2m", got.Timeout)
	}
}

func TestRepositoryLefthookConfigIsOwned(t *testing.T) {
	t.Chdir("../..")
	idx, err := (Store{FS: os.DirFS(".freshfish")}).Build()
	if err != nil {
		t.Fatal(err)
	}
	loc := mustLocator(t, idx)
	m, ok := loc.Locate("lefthook.yml")
	if !ok || m.Code != "code.cli" {
		t.Fatalf("lefthook.yml owner = %+v, %v", m, ok)
	}
}

// v2Fixture is a minimal valid graph: workflow test step runs code c owned by
// module m through business b. Negative cases overwrite individual files.
func v2Fixture() fstest.MapFS {
	return fstest.MapFS{
		"events.json":     {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json": def("workflow", "verify", `"start":"test","steps":{"test":{"business":"b","code":"c","pass":"passed","fail":"blocked"}}`),
		"nodes/b.json":    def("business", "b", `"refs":["m"]`),
		"nodes/m.json":    def("module", "m", `"refs":["c"]`),
		"nodes/c.json":    def("code", "c", `"paths":["src/"],"command":["true"]`),
	}
}

func setStepCode(f fstest.MapFS, code string) {
	f["nodes/flow.json"] = def("workflow", "verify",
		`"start":"test","steps":{"test":{"business":"b","code":"`+code+`","pass":"passed","fail":"blocked"}}`)
}

func rawCodeNode(extra string) string {
	return `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"docs":[],"tests":[]` + extra + `}`
}

func TestCodeRequiresDocsAndTestsKeys(t *testing.T) {
	base := `{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"command":["true"]`
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"missing docs", base + `,"tests":[]}`, "requires docs and tests"},
		{"missing tests", base + `,"docs":[]}`, "requires docs and tests"},
		{"explicit empty arrays", base + `,"docs":[],"tests":[]}`, ""},
		{"explicit bindings", base + `,"docs":["README.md"],"tests":["x_test.go"]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := Store{FS: fstest.MapFS{"nodes/c.json": {Data: []byte(tc.body)}}}
			_, err := s.Node("c")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("expected valid node, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q error, got %v", tc.want, err)
			}
		})
	}
}

func TestModuleMayOwnManyCodes(t *testing.T) {
	f := v2Fixture()
	f["nodes/m.json"] = def("module", "m", `"refs":["c","c2"]`)
	f["nodes/c2.json"] = def("code", "c2", `"paths":["b/"],"command":["true"]`)
	idx, err := (Store{FS: f}).Build()
	if err != nil {
		t.Fatal(err)
	}
	loc := mustLocator(t, idx)
	for p, code := range map[string]string{"src/x.go": "c", "b/x.go": "c2"} {
		m, ok := loc.Locate(p)
		if !ok || m.Code != code || m.Module != "m" {
			t.Fatalf("%s: %+v ok=%v", p, m, ok)
		}
	}

	// A code without any owning module is rejected by Build.
	orphan := v2Fixture()
	orphan["nodes/c2.json"] = def("code", "c2", `"paths":["b/"],"command":["true"]`)
	if _, err := (Store{FS: orphan}).Build(); err == nil || !strings.Contains(err.Error(), "no owning module") {
		t.Fatalf("want no owning module error, got %v", err)
	}
}

func TestWorkflowStepRequiresOwnedCodeAndCommand(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		if _, err := (Store{FS: v2Fixture()}).Build(); err != nil {
			t.Fatal(err)
		}
	})

	// Step code owned by another module is rejected.
	wrongOwner := v2Fixture()
	wrongOwner["nodes/m2.json"] = def("module", "m2", `"refs":["c2"]`)
	wrongOwner["nodes/c2.json"] = def("code", "c2", `"paths":["b/"],"command":["true"]`)
	setStepCode(wrongOwner, "c2")
	if _, err := (Store{FS: wrongOwner}).Build(); err == nil || !strings.Contains(err.Error(), "not owned") {
		t.Fatalf("want not-owned error, got %v", err)
	}

	// Referenced code without a command is rejected.
	noCommand := v2Fixture()
	noCommand["nodes/c.json"] = &fstest.MapFile{Data: []byte(
		`{"kind":"code","summary":"s","entry":"e","verify":"v","paths":["src/"],"docs":[],"tests":[]}`)}
	if _, err := (Store{FS: noCommand}).Build(); err == nil || !strings.Contains(err.Error(), "command") {
		t.Fatalf("want command error, got %v", err)
	}

	// Missing code node.
	missing := v2Fixture()
	setStepCode(missing, "ghost")
	if _, err := (Store{FS: missing}).Build(); err == nil || !strings.Contains(err.Error(), "expected code") {
		t.Fatalf("want expected code error, got %v", err)
	}

	// Code id pointing at a non-code node.
	wrongKind := v2Fixture()
	setStepCode(wrongKind, "m")
	if _, err := (Store{FS: wrongKind}).Build(); err == nil || !strings.Contains(err.Error(), "expected code") {
		t.Fatalf("want expected code error, got %v", err)
	}
}

func TestValidCommandName(t *testing.T) {
	for _, name := range []string{"", ".", "..", "/bin/sh", `a\b`, "a b", "a\tb", "a\x00b"} {
		if ValidCommandName(name) {
			t.Errorf("%q must be invalid", name)
		}
	}
	for _, name := range []string{"go", "true", "a.b", "npm", "node123"} {
		if !ValidCommandName(name) {
			t.Errorf("%q must be valid", name)
		}
	}
	if ValidCommandName("scope/pkg") {
		t.Error("slash must be invalid")
	}
}

func TestCodeExecutionFields(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra string
		want  string
	}{
		{"dir traversal", `,"dir":"../x"`, "dir"},
		{"timeout zero", `,"timeout":"0s"`, "timeout"},
		{"timeout bad", `,"timeout":"bad"`, "timeout"},
		{"command slash", `,"command":["/bin/sh"]`, "command"},
		{"depends self", `,"dependsOn":["c"]`, "dependsOn"},
		{"depends duplicate", `,"dependsOn":["x","x"]`, "dependsOn"},
		{"valid timeout", `,"timeout":"2m"`, ""},
		{"valid dotted command", `,"command":["a.b"]`, ""},
		{"valid dir", `,"dir":"cmd/ok"`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := Store{FS: fstest.MapFS{"nodes/c.json": {Data: []byte(rawCodeNode(tc.extra))}}}
			_, err := s.Node("c")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("expected valid node, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q error, got %v", tc.want, err)
			}
		})
	}

	// Build resolves dependency existence and kind.
	missingDep := v2Fixture()
	missingDep["nodes/c.json"] = &fstest.MapFile{Data: []byte(rawCodeNode(`,"dependsOn":["ghost"]`))}
	if _, err := (Store{FS: missingDep}).Build(); err == nil || !strings.Contains(err.Error(), "dependsOn") {
		t.Fatalf("want dependency error, got %v", err)
	}
	nonCodeDep := v2Fixture()
	nonCodeDep["nodes/c.json"] = &fstest.MapFile{Data: []byte(rawCodeNode(`,"dependsOn":["m"]`))}
	if _, err := (Store{FS: nonCodeDep}).Build(); err == nil || !strings.Contains(err.Error(), "dependsOn") {
		t.Fatalf("want dependency kind error, got %v", err)
	}
}

func TestLimitsV2(t *testing.T) {
	n := codeNode()
	n.Summary = strings.Repeat("a", maxSummary)
	if err := n.validate(); err != nil {
		t.Fatalf("summary at limit: %v", err)
	}
	n.Summary = strings.Repeat("a", maxSummary+1)
	if err := n.validate(); err == nil || !strings.Contains(err.Error(), "summary") {
		t.Fatalf("want summary error, got %v", err)
	}

	paths := func(count int) []string {
		p := make([]string, count)
		for i := range p {
			p[i] = fmt.Sprintf("d%d/", i)
		}
		return p
	}
	n = codeNode()
	n.Paths = paths(33)
	if err := n.validate(); err != nil {
		t.Fatalf("33 paths should pass: %v", err)
	}
	n.Paths = paths(maxItems + 1)
	if err := n.validate(); err == nil || !strings.Contains(err.Error(), "too many entries") {
		t.Fatalf("want entries error for %d paths, got %v", maxItems+1, err)
	}
}

func TestConfigStrictAndValidation(t *testing.T) {
	t.Run("missing is zero", func(t *testing.T) {
		c, err := (Store{FS: fstest.MapFS{}}).Config()
		if err != nil || !reflect.DeepEqual(c, Config{}) {
			t.Fatalf("missing config: %+v %v", c, err)
		}
	})

	write := func(body string) Store {
		return Store{FS: fstest.MapFS{"config.json": {Data: []byte(body)}}}
	}

	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"unknown field", `{"allow":["npm"]}`, "unknown field"},
		{"trailing data", `{"ignore":[]} trailing`, "trailing"},
		{"ignore empty pattern", `{"ignore":[""]}`, "pattern"},
		{"ignore too many", `{"ignore":[` + strings.TrimSuffix(strings.Repeat(`"d/**",`, maxItems+1), ",") + `]}`, "too many"},
		{"site root traversal", `{"docsSiteRoot":"../x"}`, "docsSiteRoot"},
		{"blank base ref", `{"baseRef":"   "}`, "baseRef"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := write(tc.body).Config()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q error, got %v", tc.want, err)
			}
		})
	}

	valid := `{"ignore":["vendor/**","dist/**"],"docsSiteRoot":"app/docs","baseRef":"origin/release"}`
	c, err := write(valid).Config()
	if err != nil {
		t.Fatalf("valid config: %v", err)
	}
	if len(c.Ignore) != 2 || c.DocsSiteRoot != "app/docs" || c.BaseRef != "origin/release" {
		t.Fatalf("decoded config %+v", c)
	}

	oversized := Store{FS: fstest.MapFS{"config.json": {Data: []byte(strings.Repeat(" ", maxConfigFile+1))}}}
	if _, err := oversized.Config(); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("want size error, got %v", err)
	}
}
