package main

import (
	"bytes"
	"context"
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

func TestRefsMissingTest(t *testing.T) {
	newGitGraph(t)
	if err := os.Remove("cmd/ok/x_test.go"); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"refs"}, &out, &stderr); code != 1 || !strings.Contains(out.String(), "cmd/ok/x_test.go") {
		t.Fatalf("missing test path: %d, %q, %q", code, out.String(), stderr.String())
	}
}

func TestRepoLinkTarget(t *testing.T) {
	const self = "NoelOrin/agentguard"
	cases := []struct {
		name   string
		source string
		raw    string
		slug   string
		want   string
		ok     bool
	}{
		{"relative", "docs/guide/a.md", "b.md", self, "docs/guide/b.md", true},
		{"relative parent", "docs/a.md", "../b.md", self, "b.md", true},
		{"anchor stripped", "docs/a.md", "b.md#sec", self, "docs/b.md", true},
		{"query stripped", "docs/a.md", "b.md?v=1", self, "docs/b.md", true},
		{"site root", "docs/a.md", "/guide/hooks", self, "app/docs/docs/guide/hooks.md", true},
		{"github blob", "docs/a.md", "https://github.com/NoelOrin/agentguard/blob/release/README.md", self, "README.md", true},
		{"github tree", "docs/a.md", "https://github.com/NoelOrin/agentguard/tree/release/docs", self, "docs", true},
		{"foreign github", "docs/a.md", "https://github.com/other/repo/blob/main/x.md", self, "", false},
		{"external", "docs/a.md", "https://example.com/x", self, "", false},
		{"fragment", "docs/a.md", "#top", self, "", false},
		{"mailto", "docs/a.md", "mailto:a@b.c", self, "", false},
		{"github traversal", "docs/a.md", "https://github.com/NoelOrin/agentguard/blob/main/../../etc/passwd", self, "", false},
		{"github absolute", "docs/a.md", "https://github.com/NoelOrin/agentguard/blob/main//etc/passwd", self, "", false},
		{"local dotdot", "docs/a.md", "../..", self, "", false},
		{"local dotdot only", "docs/a.md", "..", self, "", false},
		{"local backslash traversal", "docs/a.md", "..%5C..%5Cetc", self, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := repoLinkTarget(tc.source, tc.raw, tc.slug)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("got (%q,%v), want (%q,%v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestGitRepoSlug(t *testing.T) {
	newGitGraph(t)
	runGit(t, "remote", "add", "origin", "https://github.com/NoelOrin/agentguard.git")
	if got := gitRepoSlug(context.Background()); got != "NoelOrin/agentguard" {
		t.Fatalf("origin slug: %q", got)
	}
	runGit(t, "remote", "set-url", "origin", "https://example.com/NoelOrin/agentguard.git")
	if got := gitRepoSlug(context.Background()); got != "" {
		t.Fatalf("non-github origin must be ignored: %q", got)
	}
}
