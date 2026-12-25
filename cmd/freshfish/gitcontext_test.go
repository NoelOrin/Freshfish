package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newGitRepo creates a committed git repository in a temp dir and chdirs in.
func newGitRepo(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "t@e.x")
	run("config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(dir, "code.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "code.txt")
	run("commit", "-qm", "init")
	t.Chdir(dir)
}

func TestGitCommandIgnoresRepositoryHooks(t *testing.T) {
	newGitRepo(t)
	g, err := resolveGit(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(g.gitDir, "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "ran")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch "+marker+"\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A gate that runs git must not invoke repository hooks.
	paths, err := g.files(context.Background())
	if err != nil || len(paths) == 0 {
		t.Fatalf("files: %v %v", paths, err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("repository hook ran during read-only git invocation")
	}
}

func TestParseRepoSlug(t *testing.T) {
	cases := map[string]string{
		"https://github.com/NoelOrin/Freshfish.git":      "NoelOrin/Freshfish",
		"https://github.com/NoelOrin/Freshfish":          "NoelOrin/Freshfish",
		"git@github.com:NoelOrin/Freshfish.git":          "NoelOrin/Freshfish",
		"ssh://git@github.com:22/NoelOrin/Freshfish.git": "NoelOrin/Freshfish",
		"https://example.com/NoelOrin/Freshfish.git":     "",
		"": "",
	}
	for in, want := range cases {
		if got := parseRepoSlug(in); got != want {
			t.Errorf("parseRepoSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGitChangeSetIncludesUntrackedAndCommitted(t *testing.T) {
	newGitRepo(t)
	base := strings.TrimSpace(runGit(t, "rev-parse", "--abbrev-ref", "HEAD"))
	runGit(t, "checkout", "-b", "feature")
	if err := os.WriteFile("committed.txt", []byte("c"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", "committed.txt")
	runGit(t, "commit", "-qm", "committed")
	runGit(t, "checkout", base)
	if err := os.WriteFile("base-only.txt", []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", "base-only.txt")
	runGit(t, "commit", "-qm", "base")
	runGit(t, "checkout", "feature")
	if err := os.MkdirAll("newdir", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("newdir/untracked file.txt", []byte("u"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths, err := gitChanged(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(paths, "|")
	for _, want := range []string{"committed.txt", "newdir/untracked file.txt"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %v", want, paths)
		}
	}
	if strings.Contains(joined, "base-only.txt") {
		t.Fatalf("base branch change leaked: %v", paths)
	}
}

func TestGitChangedFromSubdirectoryUsesRepoTop(t *testing.T) {
	newGitRepo(t)
	base := runGit(t, "rev-parse", "--abbrev-ref", "HEAD")
	if err := os.MkdirAll("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("sub/new.txt", []byte("n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir("sub")
	paths, err := gitChanged(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(paths, "|"), "sub/new.txt") {
		t.Fatalf("change from subdir: %v", paths)
	}
}

func TestGitChangedIncludesStagedEditsAndDeletions(t *testing.T) {
	newGitRepo(t)
	if err := os.WriteFile("staged.txt", []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", "staged.txt")
	if err := os.Remove("code.txt"); err != nil {
		t.Fatal(err)
	}
	paths, err := gitChanged(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(paths, "|")
	for _, want := range []string{"staged.txt", "code.txt"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %v", want, paths)
		}
	}
}

func TestGitChangedExcludesConfirmationRecordsAndKeepsBaseSemantics(t *testing.T) {
	newGitRepo(t)
	base := runGit(t, "rev-parse", "--abbrev-ref", "HEAD")
	runGit(t, "checkout", "-b", "topic")
	if err := os.MkdirAll(confirmationsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := confirmationPath("code.ok")
	if err := os.WriteFile(record, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", record)
	runGit(t, "commit", "-qm", "topic")
	runGit(t, "checkout", base)
	if err := os.WriteFile("base-move.txt", []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", "base-move.txt")
	runGit(t, "commit", "-qm", "base")
	runGit(t, "checkout", "topic")
	paths, err := gitChanged(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(paths, "|")
	if strings.Contains(joined, record) || strings.Contains(joined, confirmationsDir+"/") {
		t.Fatalf("confirmation record must be excluded: %v", paths)
	}
	if strings.Contains(joined, "base-move.txt") {
		t.Fatalf("base branch change leaked: %v", paths)
	}
}
