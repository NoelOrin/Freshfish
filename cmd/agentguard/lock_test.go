package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestLockMissingAndConfirm(t *testing.T) {
	newGraph(t)
	files := []string{"docs/ok.md"}
	var out, stderr bytes.Buffer
	if code := runLockWith(testStore(t), &out, &stderr, files); code != 1 || !strings.Contains(out.String(), "missing") {
		t.Fatalf("missing: %d, %q, %q", code, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := runConfirmWith(testStore(t), &out, &stderr, files, "abc123"); code != 0 {
		t.Fatalf("confirm: %d, %q, %q", code, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := runLockWith(testStore(t), &out, &stderr, files); code != 0 {
		t.Fatalf("confirmed: %d, %q, %q", code, out.String(), stderr.String())
	}
	if err := os.WriteFile("docs/ok.md", []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if code := runLockWith(testStore(t), &out, &stderr, files); code != 1 || !strings.Contains(out.String(), "digest") {
		t.Fatalf("changed: %d, %q, %q", code, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := runConfirmWith(testStore(t), &out, &stderr, files, "def456"); code != 0 {
		t.Fatalf("reconfirm: %d, %q", code, stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := runLockWith(testStore(t), &out, &stderr, files); code != 0 {
		t.Fatalf("reconfirmed: %d, %q", code, stderr.String())
	}
}

func TestLockRejectsUnsupportedVersion(t *testing.T) {
	newGraph(t)
	if err := os.WriteFile(".agentguard/docs.lock.json", []byte(`{"version":2,"entries":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readLock(); err == nil {
		t.Fatal("expected error for unsupported lock version")
	}
}

func TestStateDigestsSkipsDeletedFiles(t *testing.T) {
	newGraph(t)
	store := testStore(t)
	bindings, _, err := store.Bindings()
	if err != nil {
		t.Fatal(err)
	}
	idx, err := store.Index()
	if err != nil {
		t.Fatal(err)
	}
	files := []string{"docs/ok.md", "docs/deleted.md"}
	if err := os.WriteFile("docs/deleted.md", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("docs/deleted.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := stateDigests(files, idx, bindings); err != nil {
		t.Fatalf("deleted file must not hard-fail: %v", err)
	}
}

func TestConfirmedByLock(t *testing.T) {
	newGitGraph(t)
	var out, stderr bytes.Buffer
	if code := run([]string{"confirm"}, &out, &stderr); code != 0 {
		t.Fatalf("confirm: %d, %q", code, stderr.String())
	}
	scope, code := loadChangeScope(context.Background(), testStore(t), &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil })
	if code != 0 {
		t.Fatalf("scope: %d, %q", code, stderr.String())
	}
	state, err := confirmedByLock(context.Background(), testStore(t), scope)
	if err != nil {
		t.Fatal(err)
	}
	if !state["code.ok"] {
		t.Fatal("confirmed lock must accept unchanged state")
	}
	if err := os.WriteFile("cmd/ok/new.go", []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	state, err = confirmedByLock(context.Background(), testStore(t), scope)
	if err != nil || state["code.ok"] {
		t.Fatalf("digest drift must block confirmation: %v, %v", state, err)
	}
}
