package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

// TestChangeScopeClassification verifies the shared non-source classification.
func TestChangeScopeClassification(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed []string
		codes   string
	}{
		{"code-only", []string{"cmd/ok/new.go"}, `"code.ok"`},
		{"unbound-test", []string{"cmd/ok/extra_test.go"}, `{}`},
		{"bound-test-only", []string{"cmd/ok/x_test.go"}, `{}`},
		{"doc-only", []string{"docs/ok.md"}, `{}`},
		{"synced", []string{"cmd/ok/new.go", "docs/ok.md", "cmd/ok/x_test.go"}, `"code.ok"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newGraph(t)
			var stderr bytes.Buffer
			scope, code := loadChangeScope(context.Background(), testStore(t), &stderr, "HEAD",
				func(context.Context, string) ([]string, error) { return tc.changed, nil })
			if code != 0 {
				t.Fatalf("loadChangeScope: %d, %q", code, stderr.String())
			}
			if tc.codes == `{}` && len(scope.ByCode) != 0 {
				t.Fatalf("expected no source changes, got %v", scope.ByCode)
			}
			if tc.codes != `{}` && len(scope.ByCode) != 1 {
				t.Fatalf("expected code.ok, got %v", scope.ByCode)
			}
		})
	}
}

func TestStagedExcludesLockFile(t *testing.T) {
	newGitGraph(t)
	if err := os.MkdirAll(".agentguard", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docsLockPath, []byte(`{"version":1,"entries":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", docsLockPath)
	got, err := gitStaged(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("staged lock file must be excluded: %v", got)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"docs", "--staged"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"reviews":[]`) {
		t.Fatalf("docs --staged: %d, %q, %q", code, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"tests", "--staged"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"violations":[]`) {
		t.Fatalf("tests --staged: %d, %q, %q", code, out.String(), stderr.String())
	}
}
