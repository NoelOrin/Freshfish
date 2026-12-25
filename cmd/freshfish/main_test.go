package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"freshfish/internal/graph"
)

func TestGraphRepository(t *testing.T) {
	t.Chdir("../..")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"locate", "cmd/freshfish/new.go"}, `"module":"module.cli"`},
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
	const file = ".freshfish/delivery.verify.mmd"
	stored, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"graph", "delivery.verify"}, &out, &stderr); code != 0 {
		t.Fatalf("graph: exit %d: %s", code, &stderr)
	}
	if !bytes.Equal(stored, out.Bytes()) {
		t.Fatalf("%s is stale; regenerate with freshfish graph delivery.verify", file)
	}
}

// TestProjectNameConsistency guards against drift between the displayed project
// name, package metadata and doc node ownership.
func TestProjectNameConsistency(t *testing.T) {
	t.Chdir("../..")
	const name = "Freshfish"
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(readme), "# "+name+"\n") {
		t.Fatalf("README heading does not declare %s", name)
	}
	meta, err := os.ReadFile("package.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Homepage   string `json:"homepage"`
		Repository struct {
			URL string `json:"url"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(meta, &pkg); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{pkg.Homepage, pkg.Repository.URL} {
		if !strings.Contains(url, "github.com/NoelOrin/"+name) {
			t.Errorf("package URL %q does not point to NoelOrin/%s", url, name)
		}
	}
	doc, err := os.ReadFile(".freshfish/nodes/doc.freshfish.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), name+" 维护者") {
		t.Fatalf("doc node owner does not use %s", name)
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
		{"locate-many without paths", []string{"locate-many"}},
		{"confirm without code", []string{"confirm"}},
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

func TestHelp(t *testing.T) {
	commands := []string{"events", "show", "locate", "locate-many", "index", "check", "graph", "trigger", "docs", "tests", "refs", "confirm", "verify"}
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}} {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("run(%q) = %d, stderr %q", args, code, stderr.String())
		}
		for _, want := range append(commands, "usage:", "exit status:", "examples:", "freshfish help <command>") {
			if !strings.Contains(out.String(), want) {
				t.Errorf("run(%q) output missing %q:\n%s", args, want, out.String())
			}
		}
	}
}

func TestCommandHelp(t *testing.T) {
	for _, name := range []string{"events", "show", "locate", "locate-many", "index", "check", "graph", "trigger", "docs", "tests", "refs", "confirm", "verify"} {
		var out, stderr bytes.Buffer
		if code := run([]string{"help", name}, &out, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("help %s = %d, stderr %q", name, code, stderr.String())
		}
		if !strings.Contains(out.String(), "usage:") || !strings.Contains(out.String(), "freshfish "+name) {
			t.Errorf("help %s = %q", name, out.String())
		}
	}
	for _, args := range [][]string{{"show", "--help"}, {"locate", "-h"}} {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 0 || !strings.Contains(out.String(), "usage:") {
			t.Fatalf("run(%q) = %d, %q, %q", args, code, out.String(), stderr.String())
		}
	}
}

func TestHelpRejectsBadTopics(t *testing.T) {
	for _, args := range [][]string{{"help", "bogus"}, {"help", "show", "extra"}} {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "usage") {
			t.Fatalf("run(%q) = %d, %q, %q", args, code, out.String(), stderr.String())
		}
	}
}

func TestLefthookConfig(t *testing.T) {
	t.Chdir("../..")
	config, err := os.ReadFile("lefthook.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(config)
	preCommit := text
	if i := strings.Index(text, "pre-push:"); i >= 0 {
		preCommit = text[:i]
	}
	for _, want := range []string{
		"go run ./cmd/freshfish docs --staged",
		"go run ./cmd/freshfish tests --staged",
		"go run ./cmd/freshfish refs",
	} {
		if !strings.Contains(preCommit, want) {
			t.Errorf("pre-commit missing %q", want)
		}
	}
	if !strings.Contains(text, "pre-push:") || !strings.Contains(text, "go run ./cmd/freshfish trigger delivery.verify") {
		t.Error("pre-push must run delivery.verify")
	}
	meta, err := os.ReadFile("package.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Scripts         map[string]string `json:"scripts"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(meta, &pkg); err != nil {
		t.Fatal(err)
	}
	if pkg.Scripts["prepare"] != "lefthook install" || pkg.DevDependencies["lefthook"] == "" {
		t.Fatalf("package.json must install lefthook: scripts=%v devDependencies=%v", pkg.Scripts, pkg.DevDependencies)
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

func TestLocateMany(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	args := []string{"locate-many", "cmd/ok/new.go", "internal/graph/graph.go", "cmd/ok/another.go"}
	if code := run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d, %q, %q", code, out.String(), stderr.String())
	}
	var got map[string]*graph.Match
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"cmd/ok/new.go", "cmd/ok/another.go"} {
		if got[p] == nil || got[p].Module != "module.ok" {
			t.Fatalf("hit %q: %v", p, got)
		}
	}
	if hit, ok := got["internal/graph/graph.go"]; !ok || hit != nil {
		t.Fatalf("miss must be null: %v", got)
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"locate-many", "../escape"}, &out, &stderr); code != 2 {
		t.Fatalf("invalid path exit %d, stderr %q", code, stderr.String())
	}
}

func TestCheckRejectsStaleIndex(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	if code := run([]string{"check"}, &out, &stderr); code != 0 {
		t.Fatalf("fresh: %d, %q", code, stderr.String())
	}
	stale := []byte(`{"cmd/ok/":{"code":"code.ok","module":"module.ok","business":["business.ok"]}}`)
	if err := os.WriteFile(".freshfish/paths.json", stale, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"check"}, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "stale paths.json") {
		t.Fatalf("stale: %d, %q", code, stderr.String())
	}
}

func TestTriggerExitCodes(t *testing.T) {
	isolateUserConfig(t)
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

func TestTriggerRejectsUnallowedCommand(t *testing.T) {
	isolateUserConfig(t)
	newGraph(t)
	updateCodeOK(t, func(node map[string]any) {
		node["command"] = []string{"npm", "test"}
	})
	var out, stderr bytes.Buffer
	if code := run([]string{"trigger", "ok"}, &out, &stderr); code != 2 {
		t.Fatalf("unallowed command: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "not allowed") {
		t.Fatalf("stderr must contain \"not allowed\": %q", stderr.String())
	}
}

func TestTriggerDirAndTimeout(t *testing.T) {
	t.Run("timeout blocks the step", func(t *testing.T) {
		isolateUserConfig(t)
		t.Setenv("FRESHFISH_ALLOW", "sleep")
		newGraph(t)
		updateCodeOK(t, func(node map[string]any) {
			node["command"] = []string{"sleep", "5"}
			node["timeout"] = "100ms"
		})
		var out, stderr bytes.Buffer
		start := time.Now()
		code := run([]string{"trigger", "ok"}, &out, &stderr)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("timeout did not stop sleep promptly (took %v)", elapsed)
		}
		if code != 1 || !strings.Contains(out.String(), "blocked") {
			t.Fatalf("timeout: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
		}
		if !strings.Contains(stderr.String(), "step run: timeout") {
			t.Fatalf("stderr must note the timeout: %q", stderr.String())
		}
	})

	t.Run("missing dir is a start error", func(t *testing.T) {
		isolateUserConfig(t)
		newGraph(t)
		updateCodeOK(t, func(node map[string]any) {
			node["dir"] = "does-not-exist"
		})
		var out, stderr bytes.Buffer
		if code := run([]string{"trigger", "ok"}, &out, &stderr); code != 2 {
			t.Fatalf("missing dir: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
		}
	})

	t.Run("escaping dir is rejected by node validation", func(t *testing.T) {
		isolateUserConfig(t)
		newGraph(t)
		updateCodeOK(t, func(node map[string]any) {
			node["dir"] = "../x"
		})
		var out, stderr bytes.Buffer
		if code := run([]string{"trigger", "ok"}, &out, &stderr); code != 2 {
			t.Fatalf("escaping dir: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
		}
	})
}

func TestRepoConfigCannotAllowCommands(t *testing.T) {
	isolateUserConfig(t)
	newGraph(t)
	if err := os.WriteFile(".freshfish/config.json", []byte(`{"allow":["npm"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"check"}, {"trigger", "ok"}} {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 2 {
			t.Fatalf("%v: exit %d, out %q, stderr %q", args, code, out.String(), stderr.String())
		}
		if !strings.Contains(stderr.String(), "allow") {
			t.Fatalf("%v: stderr must reject the repository allow field: %q", args, stderr.String())
		}
	}
}

// updateCodeOK rewrites code.ok.json in the current graph. The derived index
// is intentionally not rebuilt: trigger resolves nodes directly and the tests
// only need the execution fields to change.
func updateCodeOK(t *testing.T, mutate func(map[string]any)) {
	t.Helper()
	path := filepath.Join(".freshfish", "nodes", "code.ok.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var node map[string]any
	if err := json.Unmarshal(b, &node); err != nil {
		t.Fatal(err)
	}
	mutate(node)
	out, err := json.MarshalIndent(node, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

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

func confirmState(value bool) confirmFunc {
	return func(context.Context, graph.Store, changeScope) (map[string]bool, error) {
		return map[string]bool{"code.ok": value}, nil
	}
}

// TestDocsReviewGate feeds change sets directly so the confirmation gate is
// covered without building a repository per case.
func TestDocsReviewGate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed []string
		out     string
		want    int
	}{
		{"code-only", []string{"cmd/ok/new.go"}, `"confirmed":false`, 1},
		{"code-and-doc", []string{"cmd/ok/new.go", "docs/ok.md"}, `"confirmed":false`, 1},
		{"doc-only", []string{"docs/ok.md"}, `"changedDocs":["docs/ok.md"]`, 1},
		{"bound-test-only", []string{"cmd/ok/x_test.go"}, `"reviews":[]`, 0},
		{"space-path", []string{"cmd/ok/sp ace/new.go"}, `"docs":["docs/ok.md"]`, 1},
		{"unowned", []string{"internal/x.go"}, `"reviews":[]`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newGraph(t)
			var out, stderr bytes.Buffer
			code := runDocsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
				func(context.Context, string) ([]string, error) { return tc.changed, nil }, confirmState(false))
			if code != tc.want || !strings.Contains(out.String(), tc.out) {
				t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}

func TestDocsPassesAfterConfirm(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	code := runDocsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil }, confirmState(true))
	if code != 0 || !strings.Contains(out.String(), `"confirmed":true`) || stderr.Len() != 0 {
		t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
}

func TestDocsReviewIncludesDocNodeKnowledge(t *testing.T) {
	newGraph(t)
	node := `{"kind":"doc","summary":"docs for ok","owner":"owner-team","review":"when code changes","paths":["docs/ok.md"],"refs":["code.ok"]}`
	if err := os.WriteFile(".freshfish/nodes/doc.ok.json", []byte(node), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"index"}, &out, &stderr); code != 0 {
		t.Fatalf("index: %d, %q", code, stderr.String())
	}
	if err := os.WriteFile(".freshfish/paths.json", out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	code := runDocsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil }, confirmState(false))
	if code != 1 {
		t.Fatalf("exit %d: %q", code, stderr.String())
	}
	for _, want := range []string{`"id":"doc.ok"`, `"owner":"owner-team"`, `"review":"when code changes"`, `"id":"module.ok"`, `"changedFiles":["cmd/ok/new.go"]`} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s in %q", want, out.String())
		}
	}
	for _, want := range []string{"请复核对应文档", "owner=owner-team", "review=when code changes", "module module.ok", "freshfish confirm"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("missing reminder %s in %q", want, stderr.String())
		}
	}
}

// TestDocsGateImpactPropagation: code.no depends on code.ok, so a source
// change in code.ok puts code.no's bound docs into the review with
// impactedBy=["code.ok"] even though code.no's own files did not change.
func TestDocsGateImpactPropagation(t *testing.T) {
	newGraph(t)
	rewriteCodeNo(t, []string{"docs/no.md"}, []string{"cmd/no/x_test.go"}, []string{"code.ok"})
	if err := os.WriteFile("docs/no.md", []byte("# no\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("cmd/no", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("cmd/no/x_test.go", []byte("package no\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	code := runDocsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil },
		confirmState(false))
	if code != 1 {
		t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
	report := out.String()
	if !strings.Contains(report, `"code":"code.no"`) ||
		!strings.Contains(report, `"impactedBy":["code.ok"]`) {
		t.Fatalf("downstream code.no review must carry impactedBy: %q", report)
	}
	if !strings.Contains(report, `"changedDocs":[]`) {
		t.Fatalf("changedDocs must be an empty array, got: %q", report)
	}
	if strings.Contains(report, `"impactedBy":[]`) {
		t.Fatalf("empty impactedBy must be omitted: %q", report)
	}

	// The tests gate propagates the same way.
	out.Reset()
	stderr.Reset()
	code = runTestsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil },
		confirmState(false))
	if code != 1 || !strings.Contains(out.String(), `"code":"code.no"`) ||
		!strings.Contains(out.String(), `"impactedBy":["code.ok"]`) {
		t.Fatalf("tests gate impact: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
}

// TestGitChanged proves the one path the fake cannot: what git actually reports.
func TestGitChanged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	newGitGraph(t)
	if err := os.WriteFile(".freshfish/events.json", []byte(`{"ok":"workflow.ok","no":"workflow.no"} `), 0o644); err != nil {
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
	for _, want := range []string{".freshfish/events.json", untracked} {
		if !got[want] {
			t.Fatalf("missing %q in %v", want, paths)
		}
	}
}

// testStore opens the graph in the current directory the way the CLI does.
func testStore(t *testing.T) graph.Store {
	t.Helper()
	dir, err := os.OpenRoot(".freshfish")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	return graph.Store{FS: dir.FS()}
}

// newGraph writes a minimal four-layer graph into a temp dir, chdirs into it and
// stores the index generated from the declarations.
func newGraph(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		".freshfish/events.json":            `{"ok":"workflow.ok","no":"workflow.no"}`,
		".freshfish/nodes/workflow.ok.json": `{"kind":"workflow","summary":"always passes","trigger":"test","gate":"pass or block","start":"run","steps":{"run":{"business":"business.ok","code":"code.ok","pass":"passed","fail":"blocked"}}}`,
		".freshfish/nodes/business.ok.json": `{"kind":"business","summary":"passing business","goal":"pass","accept":"passed","refs":["module.ok"]}`,
		".freshfish/nodes/module.ok.json":   `{"kind":"module","summary":"passing module","duty":"pass","boundary":"nothing","refs":["code.ok"]}`,
		".freshfish/nodes/code.ok.json":     `{"kind":"code","summary":"passing command","entry":"true","verify":"always passes","paths":["cmd/ok/"],"command":["true"],"docs":["docs/ok.md"],"tests":["cmd/ok/x_test.go"]}`,
		"docs/ok.md":                        "# ok\n",
		"cmd/ok/x_test.go":                  "package ok\n",
		".freshfish/nodes/workflow.no.json": `{"kind":"workflow","summary":"always blocks","trigger":"test","gate":"pass or block","start":"run","steps":{"run":{"business":"business.no","code":"code.no","pass":"passed","fail":"blocked"}}}`,
		".freshfish/nodes/business.no.json": `{"kind":"business","summary":"blocking business","goal":"fail","accept":"failed","refs":["module.no"]}`,
		".freshfish/nodes/module.no.json":   `{"kind":"module","summary":"blocking module","duty":"fail","boundary":"nothing","refs":["code.no"]}`,
		".freshfish/nodes/code.no.json":     `{"kind":"code","summary":"failing command","entry":"false","verify":"always fails","paths":["cmd/no/",".freshfish/","docs/"],"command":["false"],"docs":[],"tests":[]}`,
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
	if err := os.WriteFile(".freshfish/paths.json", out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// rewriteCodeNo replaces the shared fixture's code.no node with explicit doc
// and test bindings and optional dependsOn edges, then regenerates the index.
func rewriteCodeNo(t *testing.T, docs, tests, dependsOn []string) {
	t.Helper()
	node := map[string]any{
		"kind":    "code",
		"summary": "failing command",
		"entry":   "false",
		"verify":  "always fails",
		"paths":   []string{"cmd/no/", ".freshfish/", "docs/"},
		"command": []string{"false"},
		"docs":    nonNilStrings(docs),
		"tests":   nonNilStrings(tests),
	}
	if len(dependsOn) > 0 {
		node["dependsOn"] = dependsOn
	}
	b, err := json.MarshalIndent(node, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".freshfish/nodes/code.no.json", append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	rebuildIndex(t)
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
