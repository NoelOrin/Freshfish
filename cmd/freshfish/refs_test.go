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

func TestRefsUnboundDoc(t *testing.T) {
	newGitGraph(t)
	if err := os.WriteFile("docs/extra.md", []byte("# extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"refs"}, &out, &stderr); code != 1 || !strings.Contains(out.String(), `"unbound":["docs/extra.md"]`) {
		t.Fatalf("unbound: %d, %q, %q", code, out.String(), stderr.String())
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
	const self = "NoelOrin/Freshfish"
	cases := []struct {
		name   string
		source string
		raw    string
		slug   string
		root   string
		want   string
		ok     bool
	}{
		{"relative", "docs/guide/a.md", "b.md", self, "app/docs", "docs/guide/b.md", true},
		{"relative parent", "docs/a.md", "../b.md", self, "app/docs", "b.md", true},
		{"anchor stripped", "docs/a.md", "b.md#sec", self, "app/docs", "docs/b.md", true},
		{"query stripped", "docs/a.md", "b.md?v=1", self, "app/docs", "docs/b.md", true},
		{"site root", "docs/a.md", "/guide/hooks", self, "app/docs", "app/docs/guide/hooks.md", true},
		{"site root custom prefix", "docs/a.md", "/guide/hooks", self, "docs-site", "docs-site/guide/hooks.md", true},
		{"site root with extension", "docs/a.md", "/guide/hooks.md", self, "app/docs", "app/docs/guide/hooks.md", true},
		{"site root disabled", "docs/a.md", "/guide/hooks", self, "", "", false},
		{"github blob", "docs/a.md", "https://github.com/NoelOrin/Freshfish/blob/release/README.md", self, "app/docs", "README.md", true},
		{"github tree", "docs/a.md", "https://github.com/NoelOrin/Freshfish/tree/release/docs", self, "app/docs", "docs", true},
		{"foreign github", "docs/a.md", "https://github.com/other/repo/blob/main/x.md", self, "app/docs", "", false},
		{"external", "docs/a.md", "https://example.com/x", self, "app/docs", "", false},
		{"fragment", "docs/a.md", "#top", self, "app/docs", "", false},
		{"mailto", "docs/a.md", "mailto:a@b.c", self, "app/docs", "", false},
		{"github traversal", "docs/a.md", "https://github.com/NoelOrin/Freshfish/blob/main/../../etc/passwd", self, "app/docs", "", false},
		{"github absolute", "docs/a.md", "https://github.com/NoelOrin/Freshfish/blob/main//etc/passwd", self, "app/docs", "", false},
		{"local dotdot", "docs/a.md", "../..", self, "app/docs", "", false},
		{"local dotdot only", "docs/a.md", "..", self, "app/docs", "", false},
		{"local backslash traversal", "docs/a.md", "..%5C..%5Cetc", self, "app/docs", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := repoLinkTarget(tc.source, tc.raw, tc.slug, tc.root)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("got (%q,%v), want (%q,%v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestStripMarkdownCode(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{
			"backtick fence",
			"before\n```go\n[x](missing.md)\n```\nafter\n",
		},
		{
			"indented fence and longer closing run",
			"before\n  ```\n[x](missing.md)\n ```` \nafter\n",
		},
		{
			"tilde fence",
			"before\n~~~\n[x](missing.md)\n~~~\nafter\n",
		},
		{
			"unclosed fence to end of file",
			"before\n```\n[x](missing.md)\n",
		},
		{
			"inline single backticks",
			"see `[y](also.md)` now\n",
		},
		{
			"inline multi backticks",
			"see ``[x](missing.md) ` inner `` now\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := stripMarkdownCode([]byte(tc.in))
			if bytes.Count(out, []byte("\n")) != bytes.Count([]byte(tc.in), []byte("\n")) {
				t.Fatalf("newline count changed: in=%d out=%d (%q)",
					bytes.Count([]byte(tc.in), []byte("\n")), bytes.Count(out, []byte("\n")), out)
			}
			if strings.Contains(string(out), "missing.md") || strings.Contains(string(out), "also.md") {
				t.Fatalf("code span not stripped: %q", out)
			}
			if len(mdLinkPattern.FindAllSubmatch(out, -1)) != 0 {
				t.Fatalf("links still match inside code: %q", out)
			}
		})
	}

	t.Run("link outside code survives", func(t *testing.T) {
		in := "before [ok](real.md) after\n```\n[x](missing.md)\n```\n"
		out := stripMarkdownCode([]byte(in))
		if !strings.Contains(string(out), "[ok](real.md)") {
			t.Fatalf("outside link removed: %q", out)
		}
		if len(mdLinkPattern.FindAllSubmatch(out, -1)) != 1 {
			t.Fatalf("expected one surviving link, got %q", out)
		}
	})
}

func writeRefsConfig(t *testing.T, body string) {
	t.Helper()
	if err := os.MkdirAll(".freshfish", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".freshfish/config.json", []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRefsIgnoresConfiguredPaths(t *testing.T) {
	newGitGraph(t)
	for name, body := range map[string]string{
		"vendor/a.go":      "package vendor\n",
		"vendor/README.md": "# vendor\n\n[missing](nope.md)\n",
	} {
		if err := os.MkdirAll(dirOf(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeRefsConfig(t, `{"ignore":["vendor/**"]}`)
	var out, stderr bytes.Buffer
	if code := run([]string{"refs"}, &out, &stderr); code != 0 {
		t.Fatalf("ignored vendor: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
	if strings.Contains(out.String(), "vendor/") {
		t.Fatalf("ignored paths leaked into report: %s", out.String())
	}

	// Removing the ignore restores unowned/unbound/broken-link detection.
	writeRefsConfig(t, `{}`)
	out.Reset()
	stderr.Reset()
	code := run([]string{"refs"}, &out, &stderr)
	if code != 1 {
		t.Fatalf("without ignore: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
	for _, want := range []string{
		`"unowned":["vendor/README.md","vendor/a.go"]`,
		`"unbound":["vendor/README.md"]`,
		`"target":"vendor/nope.md"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s in %s", want, out.String())
		}
	}
}

func TestRefsSiteRootConfig(t *testing.T) {
	newGitGraph(t)
	if err := os.WriteFile("docs/ok.md", []byte("# ok\n\n[missing](/does-not-exist)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// No docsSiteRoot: site-root links are not repo targets and are skipped.
	var out, stderr bytes.Buffer
	if code := run([]string{"refs"}, &out, &stderr); code != 0 {
		t.Fatalf("unconfigured site root: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
	if strings.Contains(out.String(), "does-not-exist") {
		t.Fatalf("site-root link must be skipped without docsSiteRoot: %s", out.String())
	}

	writeRefsConfig(t, `{"docsSiteRoot":"app/docs"}`)
	out.Reset()
	stderr.Reset()
	code := run([]string{"refs"}, &out, &stderr)
	if code != 1 || !strings.Contains(out.String(), `app/docs/does-not-exist.md`) {
		t.Fatalf("configured site root: exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
}

func TestRefsMalformedConfig(t *testing.T) {
	for _, body := range []string{
		`{"ignore":[""]}`,
		`{"unknownField":true}`,
		`{"docsSiteRoot":"../escape"}`,
	} {
		t.Run(body, func(t *testing.T) {
			newGitGraph(t)
			writeRefsConfig(t, body)
			var out, stderr bytes.Buffer
			if code := run([]string{"refs"}, &out, &stderr); code != 2 {
				t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), "config.json") {
				t.Fatalf("stderr should name config.json: %q", stderr.String())
			}
		})
	}
}

func dirOf(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "."
	}
	return p[:i]
}

func TestGitRepoSlug(t *testing.T) {
	newGitGraph(t)
	runGit(t, "remote", "add", "origin", "https://github.com/NoelOrin/Freshfish.git")
	if got := gitRepoSlug(context.Background()); got != "NoelOrin/Freshfish" {
		t.Fatalf("origin slug: %q", got)
	}
	runGit(t, "remote", "set-url", "origin", "https://example.com/NoelOrin/Freshfish.git")
	if got := gitRepoSlug(context.Background()); got != "" {
		t.Fatalf("non-github origin must be ignored: %q", got)
	}
}
