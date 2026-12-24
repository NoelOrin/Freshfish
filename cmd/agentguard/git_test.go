package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func runGit(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestGitStaged(t *testing.T) {
	newGitGraph(t)
	if err := os.WriteFile("cmd/ok/staged.go", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", "cmd/ok/staged.go")
	got, err := gitStaged(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(got, " "), "cmd/ok/staged.go") {
		t.Fatalf("staged: %v", got)
	}
}

func TestGitChangedUsesMergeBase(t *testing.T) {
	newGitGraph(t)
	base := runGit(t, "rev-parse", "--abbrev-ref", "HEAD")
	runGit(t, "checkout", "-b", "feature")
	if err := os.WriteFile("cmd/ok/feature.go", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", "cmd/ok/feature.go")
	runGit(t, "commit", "-m", "feature")
	runGit(t, "checkout", base)
	if err := os.WriteFile("cmd/ok/base.go", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", "cmd/ok/base.go")
	runGit(t, "commit", "-m", "base")
	runGit(t, "checkout", "feature")
	got, err := gitChanged(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got, " ")
	if !strings.Contains(joined, "cmd/ok/feature.go") || strings.Contains(joined, "cmd/ok/base.go") {
		t.Fatalf("merge-base diff: %v", got)
	}
}

func TestGitChangedFiltersLockFile(t *testing.T) {
	newGitGraph(t)
	if err := os.WriteFile("cmd/ok/new.go", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".agentguard/docs.lock.json", []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	connected, err := gitChanged(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range connected {
		if p == ".agentguard/docs.lock.json" {
			t.Fatalf("generated lock file must be filtered out: %v", connected)
		}
	}
}
