package main

import (
	"bytes"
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
