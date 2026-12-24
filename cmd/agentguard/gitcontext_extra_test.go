package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveGitReturnsAbsoluteRoots(t *testing.T) {
	newGitRepo(t)
	g, err := resolveGit(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(g.root) || !filepath.IsAbs(g.gitDir) {
		t.Fatalf("expected absolute paths: %+v", g)
	}
	if _, err := os.Stat(filepath.Join(g.root, ".git")); err != nil {
		t.Fatalf("root does not contain .git: %v", err)
	}
	if filepath.Base(g.gitDir) != ".git" {
		t.Fatalf("unexpected gitDir: %q", g.gitDir)
	}
}

func TestGitReadsIgnoreFsmonitorConfig(t *testing.T) {
	newGitRepo(t)
	marker := filepath.Join(t.TempDir(), "marker")
	runGit(t, "config", "core.fsmonitor", "touch "+marker)
	if _, err := cachedGit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := gitChanged(context.Background(), "HEAD"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("repository fsmonitor command executed during git read")
	}
}
