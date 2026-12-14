package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGraphRepository(t *testing.T) {
	t.Chdir("../..")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"locate", "cmd/agentguard/new.go"}, `"module":"module.cli"`},
		{[]string{"show", "module.cli"}, `"kind":"module"`},
		{[]string{"show", "module.cli"}, `"duty"`},
		{[]string{"graph", "delivery.verify"}, "flowchart TD"},
		{[]string{"check"}, ""},
	} {
		var out, stderr bytes.Buffer
		if code := run(tc.args, &out, &stderr); code != 0 || !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%v: %d, %q, %q", tc.args, code, out.String(), stderr.String())
		}
	}
}

func TestStoredDeliveryDiagram(t *testing.T) {
	t.Chdir("../..")
	const file = ".agentguard/delivery.verify.mmd"
	stored, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"graph", "delivery.verify"}, &out, &stderr); code != 0 {
		t.Fatalf("graph: exit %d: %s", code, &stderr)
	}
	if !bytes.Equal(stored, out.Bytes()) {
		t.Fatalf("%s is stale; regenerate with agentguard graph delivery.verify", file)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no command", nil},
		{"unknown command", []string{"bogus"}},
		{"missing argument", []string{"show"}},
		{"extra argument", []string{"index", "extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			if code := run(tc.args, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "usage") {
				t.Fatalf("run(%q) = %d, stderr %q", tc.args, code, stderr.String())
			}
		})
	}
}

func TestShowRejectsInvalidNode(t *testing.T) {
	newGraph(t)
	for _, id := range []string{"missing", "Illegal", ".."} {
		var out, stderr bytes.Buffer
		if code := run([]string{"show", id}, &out, &stderr); code != 2 || stderr.Len() == 0 {
			t.Fatalf("show %q = %d, stderr %q", id, code, stderr.String())
		}
	}
}

func TestLocateExitCodes(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	if code := run([]string{"locate", "cmd/ok/new.go"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"module":"module.ok"`) {
		t.Fatalf("hit: %d, %q, %q", code, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"locate", "internal/graph/graph.go"}, &out, &stderr); code != 1 || !strings.Contains(stderr.String(), "no graph owner") {
		t.Fatalf("miss: %d, %q, %q", code, out.String(), stderr.String())
	}
}

func TestCheckRejectsStaleIndex(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	if code := run([]string{"check"}, &out, &stderr); code != 0 {
		t.Fatalf("fresh: %d, %q", code, stderr.String())
	}
	stale := []byte(`{"cmd/ok/":{"code":"code.ok","module":"module.ok","business":["business.ok"]}}`)
	if err := os.WriteFile(".agentguard/paths.json", stale, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"check"}, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "stale paths.json") {
		t.Fatalf("stale: %d, %q", code, stderr.String())
	}
}

func TestTriggerExitCodes(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	if code := run([]string{"trigger", "ok"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"passed"`) {
		t.Fatalf("passed: %d, %q, %q", code, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"trigger", "no"}, &out, &stderr); code != 1 || !strings.Contains(out.String(), "blocked") {
		t.Fatalf("blocked: %d, %q, %q", code, out.String(), stderr.String())
	}
}

// newGraph writes a minimal four-layer graph into a temp dir, chdirs into it and
// stores the index generated from the declarations.
func newGraph(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		".agentguard/events.json":            `{"ok":"workflow.ok","no":"workflow.no"}`,
		".agentguard/nodes/workflow.ok.json": `{"kind":"workflow","summary":"always passes","trigger":"test","gate":"pass or block","start":"run","steps":{"run":{"business":"business.ok","pass":"passed","fail":"blocked"}}}`,
		".agentguard/nodes/business.ok.json": `{"kind":"business","summary":"passing business","goal":"pass","accept":"passed","refs":["module.ok"]}`,
		".agentguard/nodes/module.ok.json":   `{"kind":"module","summary":"passing module","duty":"pass","boundary":"nothing","refs":["code.ok"]}`,
		".agentguard/nodes/code.ok.json":     `{"kind":"code","summary":"passing command","entry":"true","verify":"always passes","paths":["cmd/ok/"],"command":["true"]}`,
		".agentguard/nodes/workflow.no.json": `{"kind":"workflow","summary":"always blocks","trigger":"test","gate":"pass or block","start":"run","steps":{"run":{"business":"business.no","pass":"passed","fail":"blocked"}}}`,
		".agentguard/nodes/business.no.json": `{"kind":"business","summary":"blocking business","goal":"fail","accept":"failed","refs":["module.no"]}`,
		".agentguard/nodes/module.no.json":   `{"kind":"module","summary":"blocking module","duty":"fail","boundary":"nothing","refs":["code.no"]}`,
		".agentguard/nodes/code.no.json":     `{"kind":"code","summary":"failing command","entry":"false","verify":"always fails","paths":["cmd/no/"],"command":["false"]}`,
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	var out, stderr bytes.Buffer
	if code := run([]string{"index"}, &out, &stderr); code != 0 {
		t.Fatalf("index: %d, %q", code, stderr.String())
	}
	if err := os.WriteFile(".agentguard/paths.json", out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
