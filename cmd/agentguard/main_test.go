package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for name, contents := range map[string]string{
		"AGENTS.md":  "## Context routes\n\n| Path | Lessons | Style | Contract |\n| --- | --- | --- | --- |\n| pkg | LESSONS.md | STYLE.md | CONTRACT.md |\n| broken | LESSONS.md | STYLE.md | missing.md |\n",
		"LESSONS.md": "lesson", "STYLE.md": "style", "CONTRACT.md": "contract",
		"go.mod": "module example.test/sample\n\ngo 1.24.0\n",
		"a.go":   "package sample\nimport \"regexp\"\nvar a = regexp.MustCompile(`a`)\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name           string
		args           []string
		code           int
		stdout, stderr string
	}{
		{"route", []string{"route", "pkg/a.go"}, 0, "## LESSONS.md\n\nlesson\n\n## STYLE.md\n\nstyle\n\n## CONTRACT.md\n\ncontract\n\n", ""},
		{"no match", []string{"route", "elsewhere"}, 1, "", "no context route matches"},
		{"broken route", []string{"route", "broken"}, 2, "", "missing.md"},
		{"bad command", []string{"unknown"}, 2, "", "usage:"},
		{"bare route", []string{"route"}, 2, "", "usage:"},
		{"guard violation", []string{"check"}, 1, "", "a.go:3:9: no-eager-regexp"},
		{"guard load error", []string{"check", "./absent/..."}, 2, "", "./absent/..."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tc.args, &out, &errOut)
			if code != tc.code || out.String() != tc.stdout || (tc.stderr == "" && errOut.Len() != 0) || !strings.Contains(errOut.String(), tc.stderr) {
				t.Fatalf("run = %d, stdout %q, stderr %q", code, &out, &errOut)
			}
		})
	}
	if err := os.WriteFile("a.go", []byte("package sample\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"check", "."}, &out, &errOut); code != 0 || out.Len() != 0 || errOut.Len() != 0 {
		t.Fatalf("clean check: %d; %q; %q", code, &out, &errOut)
	}
}
