package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// repoWithoutGit builds the graph in a directory that is not a git work tree.
func repoWithoutGit(t *testing.T) {
	t.Helper()
	newGraph(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", t.TempDir())
	if _, err := os.Stat(".git"); err == nil {
		t.Fatal("test repo unexpectedly has .git")
	}
}

// Gate commands that need repository state must fail with a readable reason
// (exit 2) instead of leaking raw git diagnostics.
func TestGatesOutsideGitRepository(t *testing.T) {
	for _, argv := range [][]string{
		{"docs", "HEAD"},
		{"tests", "HEAD"},
		{"docs", "--staged"},
		{"tests", "--staged"},
		{"refs"},
		{"verify"},
		{"confirm", "code.ok"},
	} {
		t.Run(strings.Join(argv, "_"), func(t *testing.T) {
			repoWithoutGit(t)
			var out, stderr bytes.Buffer
			code := run(argv, &out, &stderr)
			if code != 2 || !strings.Contains(stderr.String(), "git") {
				t.Fatalf("%v: exit %d, stderr %q", argv, code, stderr.String())
			}
			if strings.Contains(stderr.String(), "fatal:") {
				t.Fatalf("%v leaked raw git output: %q", argv, stderr.String())
			}
		})
	}
}

// VCS-independent commands keep working without a git repository.
func TestGraphCommandsDoNotNeedGit(t *testing.T) {
	repoWithoutGit(t)
	for _, argv := range [][]string{
		{"events"},
		{"show", "module.ok"},
		{"locate", "cmd/ok/new.go"},
		{"locate-many", "cmd/ok/new.go"},
		{"index"},
		{"check"},
		{"graph", "ok"},
	} {
		var out, stderr bytes.Buffer
		if code := run(argv, &out, &stderr); code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", argv, code, stderr.String())
		}
	}
}
