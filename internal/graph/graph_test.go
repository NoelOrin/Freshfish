package graph

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
)

// def builds a node definition carrying the knowledge fields its kind requires.
func def(kind, summary, extra string) *fstest.MapFile {
	knowledge := map[string]string{
		"workflow": `"trigger":"on verify","gate":"pass or block"`,
		"business": `"goal":"reach the goal","accept":"goal reached"`,
		"module":   `"duty":"owns it","boundary":"nothing else"`,
		"code":     `"entry":"start here","verify":"command passes"`,
	}[kind]
	body := `{"kind":"` + kind + `","summary":"` + summary + `",` + knowledge
	if extra != "" {
		body += "," + extra
	}
	return &fstest.MapFile{Data: []byte(body + "}")}
}

func TestFlow(t *testing.T) {
	f := fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify the project", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "runs tests", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test entry", `"paths":["src/"],"command":["go","test"]`),
	}
	s := Store{FS: f}
	idx, e := s.Build()
	if e != nil {
		t.Fatal(e)
	}
	m, ok := idx.Locate("src/new.go")
	if !ok || m.Code != "code" || m.Module != "mod" {
		t.Fatal(m, ok)
	}
	if _, ok := idx.Locate("srcx/new.go"); ok {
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
	result, e := s.Trigger(context.Background(), "verify", func(context.Context, []string) (bool, error) { return false, nil })
	if e != nil || result != "blocked" {
		t.Fatal(result, e)
	}
}

func TestTriggerSkipsUnreachedBranch(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"first","steps":{"first":{"business":"verify","pass":"passed","fail":"recovery"},"recovery":{"business":"missing","pass":"passed","fail":"blocked"}}`),
		"nodes/verify.json": def("business", "verify", `"refs":["mod"]`),
		"nodes/mod.json":    def("module", "verify", `"refs":["code"]`),
		"nodes/code.json":   def("code", "test", `"paths":["src/"],"command":["test"]`),
	}}
	result, err := s.Trigger(context.Background(), "verify", func(context.Context, []string) (bool, error) { return true, nil })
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
	i := Index{"src/": {Code: "root"}, "src/lib/": {Code: "lib"}, "src/lib/main.go": {Code: "main"}}
	for path, want := range map[string]string{"src/lib/main.go": "main", "src/lib/new.go": "lib", "src/library/a.go": "root"} {
		if m, ok := i.Locate(path); !ok || m.Code != want {
			t.Errorf("%s: %v, %v", path, m, ok)
		}
	}
}

func TestBuildRejectsDuplicatePath(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","pass":"passed","fail":"blocked"}}`),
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

func TestBuildRejectsSharedCode(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   def("workflow", "verify", `"start":"test","steps":{"test":{"business":"verify","pass":"passed","fail":"blocked"}}`),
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
	for path, want := range map[string]string{"src/main.go": "entry", "src/new.go": "code"} {
		if m, ok := idx.Locate(path); !ok || m.Code != want {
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
		"nodes/flow.json": def("workflow", "verify", `"start":"first","steps":{"first":{"business":"verify","pass":"passed","fail":"recover"},"recover":{"business":"retry","pass":"passed","fail":"blocked"}}`),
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
	return Node{Kind: "code", Summary: "entry", Entry: "start here", Verify: "passes", Paths: []string{"src/"}, Command: []string{"true"}}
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
	n.Body = strings.Repeat("b", 4096)
	if err := n.validate(); err != nil {
		t.Fatalf("body at limit: %v", err)
	}
	n.Body = strings.Repeat("b", 4097)
	if err := n.validate(); err == nil || !strings.Contains(err.Error(), "body") {
		t.Fatalf("want body error, got %v", err)
	}
	n = moduleNode()
	n.Duty = strings.Repeat("d", 513)
	if err := n.validate(); err == nil || !strings.Contains(err.Error(), "duty") {
		t.Fatalf("want duty error, got %v", err)
	}
}
