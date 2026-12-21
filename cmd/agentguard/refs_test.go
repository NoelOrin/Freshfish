package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRefsClean(t *testing.T) {
	newGitGraph(t)
	var out, stderr bytes.Buffer
	if code := run([]string{"refs"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"issues":[]`) {
		t.Fatalf("clean refs: %d, %q, %q", code, out.String(), stderr.String())
	}
}

func TestRefsBrokenLink(t *testing.T) {
	newGitGraph(t)
	if err := os.WriteFile("docs/ok.md", []byte("[missing](nope.md)"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"refs"}, &out, &stderr); code != 1 || !strings.Contains(out.String(), "nope.md") {
		t.Fatalf("broken link: %d, %q, %q", code, out.String(), stderr.String())
	}
}

func TestRefsMissingDoc(t *testing.T) {
	newGitGraph(t)
	if err := os.Remove("docs/ok.md"); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"refs"}, &out, &stderr); code != 1 || !strings.Contains(out.String(), "docs/ok.md") {
		t.Fatalf("missing doc: %d, %q, %q", code, out.String(), stderr.String())
	}
}

func TestRefsUnowned(t *testing.T) {
	newGitGraph(t)
	if err := os.WriteFile("loose.txt", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"refs"}, &out, &stderr); code != 1 || !strings.Contains(out.String(), "loose.txt") {
		t.Fatalf("unowned: %d, %q, %q", code, out.String(), stderr.String())
	}
}
