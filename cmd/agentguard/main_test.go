package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentguard/internal/graph"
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

// TestDocsViolations feeds change sets directly so the gate's verdict is covered
// without building a repository per case.
func TestDocsViolations(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed []string
		want    int
		out     string
	}{
		{"code-only", []string{"cmd/ok/new.go"}, 1, `"code":"code.ok"`},
		{"synced", []string{"cmd/ok/new.go", "docs/ok.md"}, 0, `"violations":[]`},
		{"doc-only", []string{"docs/ok.md"}, 0, `"violations":[]`},
		{"space-path", []string{"cmd/ok/sp ace/new.go"}, 1, `"docs":["docs/ok.md"]`},
		{"unowned", []string{"internal/x.go"}, 0, `"violations":[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newGraph(t)
			var out, stderr bytes.Buffer
			code := runDocsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
				func(context.Context, string) ([]string, error) { return tc.changed, nil })
			if code != tc.want || !strings.Contains(out.String(), tc.out) {
				t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}

// TestGitChanged proves the one path the fake cannot: what git actually reports.
func TestGitChanged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	newGitGraph(t)
	if err := os.WriteFile(".agentguard/events.json", []byte(`{"ok":"workflow.ok","no":"workflow.no"} `), 0o644); err != nil {
		t.Fatal(err)
	}
	untracked := filepath.Join("cmd", "ok", "sp ace", "new.go")
	if err := os.MkdirAll(filepath.Dir(untracked), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(untracked, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths, err := gitChanged(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, p := range paths {
		got[p] = true
	}
	for _, want := range []string{".agentguard/events.json", untracked} {
		if !got[want] {
			t.Fatalf("missing %q in %v", want, paths)
		}
	}
}

// testStore opens the graph in the current directory the way the CLI does.
func testStore(t *testing.T) graph.Store {
	t.Helper()
	dir, err := os.OpenRoot(".agentguard")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	return graph.Store{FS: dir.FS()}
}

func newGraph(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		".agentguard/events.json":            `{"ok":"workflow.ok","no":"workflow.no"}`,
		".agentguard/nodes/workflow.ok.json": `{"kind":"workflow","summary":"always passes","trigger":"test","gate":"pass or block","start":"run","steps":{"run":{"business":"business.ok","pass":"passed","fail":"blocked"}}}`,
		".agentguard/nodes/business.ok.json": `{"kind":"business","summary":"passing business","goal":"pass","accept":"passed","refs":["module.ok"]}`,
		".agentguard/nodes/module.ok.json":   `{"kind":"module","summary":"passing module","duty":"pass","boundary":"nothing","refs":["code.ok"]}`,
		".agentguard/nodes/code.ok.json":     `{"kind":"code","summary":"passing command","entry":"true","verify":"always passes","paths":["cmd/ok/"],"command":["true"],"docs":["docs/ok.md"]}`,
		"docs/ok.md":                         "# ok\n",
		".agentguard/nodes/workflow.no.json": `{"kind":"workflow","summary":"always blocks","trigger":"test","gate":"pass or block","start":"run","steps":{"run":{"business":"business.no","pass":"passed","fail":"blocked"}}}`,
		".agentguard/nodes/business.no.json": `{"kind":"business","summary":"blocking business","goal":"fail","accept":"failed","refs":["module.no"]}`,
		".agentguard/nodes/module.no.json":   `{"kind":"module","summary":"blocking module","duty":"fail","boundary":"nothing","refs":["code.no"]}`,
		".agentguard/nodes/code.no.json":     `{"kind":"code","summary":"failing command","entry":"false","verify":"always fails","paths":["cmd/no/",".agentguard/","docs/"],"command":["false"]}`,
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
