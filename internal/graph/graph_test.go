package graph

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
)

func TestFlow(t *testing.T) {
	f := fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   {Data: []byte(`{"kind":"workflow","summary":"verify","start":"test","steps":{"test":{"business":"verify","pass":"passed","fail":"blocked"}}}`)},
		"nodes/verify.json": {Data: []byte(`{"kind":"business","summary":"verify the project","refs":["mod"]}`)},
		"nodes/mod.json":    {Data: []byte(`{"kind":"module","summary":"runs tests","refs":["code"]}`)},
		"nodes/code.json":   {Data: []byte(`{"kind":"code","summary":"test entry","paths":["src/"],"command":["go","test"]}`)},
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
	f["nodes/mod.json"] = &fstest.MapFile{Data: []byte(`{"kind":"module","summary":"runs tests","refs":["code"]}`)}
	result, e := s.Trigger(context.Background(), "verify", func(context.Context, []string) (bool, error) { return false, nil })
	if e != nil || result != "blocked" {
		t.Fatal(result, e)
	}
}

func TestTriggerSkipsUnreachedBranch(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   {Data: []byte(`{"kind":"workflow","summary":"verify","start":"first","steps":{"first":{"business":"verify","pass":"passed","fail":"recovery"},"recovery":{"business":"missing","pass":"passed","fail":"blocked"}}}`)},
		"nodes/verify.json": {Data: []byte(`{"kind":"business","summary":"verify","refs":["mod"]}`)},
		"nodes/mod.json":    {Data: []byte(`{"kind":"module","summary":"verify","refs":["code"]}`)},
		"nodes/code.json":   {Data: []byte(`{"kind":"code","summary":"test","paths":["src/"],"command":["test"]}`)},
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
		"nodes/flow.json":   {Data: []byte(`{"kind":"workflow","summary":"verify","start":"test","steps":{"test":{"business":"verify","pass":"passed","fail":"blocked"}}}`)},
		"nodes/verify.json": {Data: []byte(`{"kind":"business","summary":"verify the project","refs":["mod"]}`)},
		"nodes/mod.json":    {Data: []byte(`{"kind":"module","summary":"runs tests","refs":["code"]}`)},
		"nodes/code.json":   {Data: []byte(`{"kind":"code","summary":"test entry","paths":["src/lib"],"command":["go","test"]}`)},
		"nodes/mod2.json":   {Data: []byte(`{"kind":"module","summary":"runs lint","refs":["code2"]}`)},
		"nodes/code2.json":  {Data: []byte(`{"kind":"code","summary":"lint entry","paths":["src/lib/"],"command":["go","vet"]}`)},
	}}
	_, err := s.Build()
	if err == nil || !strings.Contains(err.Error(), `"src/lib"`) || !strings.Contains(err.Error(), "claimed by") {
		t.Fatalf("expected duplicate path error, got %v", err)
	}
}

func TestBuildRejectsSharedCode(t *testing.T) {
	s := Store{FS: fstest.MapFS{
		"events.json":       {Data: []byte(`{"verify":"flow"}`)},
		"nodes/flow.json":   {Data: []byte(`{"kind":"workflow","summary":"verify","start":"test","steps":{"test":{"business":"verify","pass":"passed","fail":"blocked"}}}`)},
		"nodes/verify.json": {Data: []byte(`{"kind":"business","summary":"verify the project","refs":["mod"]}`)},
		"nodes/mod.json":    {Data: []byte(`{"kind":"module","summary":"runs tests","refs":["code"]}`)},
		"nodes/mod2.json":   {Data: []byte(`{"kind":"module","summary":"runs lint","refs":["code"]}`)},
		"nodes/code.json":   {Data: []byte(`{"kind":"code","summary":"test entry","paths":["src/"],"command":["go","test"]}`)},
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
		"nodes/flow.json": {Data: []byte(`{"kind":"workflow","summary":"verify","start":"first","steps":{"first":{"business":"verify","pass":"passed","fail":"recover"},"recover":{"business":"retry","pass":"passed","fail":"blocked"}}}`)},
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
