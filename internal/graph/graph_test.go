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
