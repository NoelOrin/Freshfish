package graph

import "testing"

func TestPatternMatching(t *testing.T) {
	dir, err := CompilePattern("cmd/ok/")
	if err != nil {
		t.Fatal(err)
	}
	if !dir.Match("cmd/ok/a.go") {
		t.Fatal("directory prefix must match descendants")
	}
	if dir.Match("cmd/okx/a.go") {
		t.Fatal("prefix must be segment-aware: cmd/ok/ must not match cmd/okx/")
	}
	if dir.Match("x/cmd/ok/a.go") {
		t.Fatal("match must be anchored at the start")
	}

	exact, err := CompilePattern("cmd/ok/a.go")
	if err != nil {
		t.Fatal(err)
	}
	if !exact.Match("cmd/ok/a.go") {
		t.Fatal("exact file must match itself")
	}
	if exact.Match("cmd/ok/a.go.bak") || exact.Match("cmd/ok/sub/a.go") {
		t.Fatal("exact file must not match other paths")
	}

	single, err := CompilePattern("cmd/*/a.go")
	if err != nil {
		t.Fatal(err)
	}
	if !single.Match("cmd/ok/a.go") {
		t.Fatal("* must match one path segment")
	}
	if single.Match("cmd/ok/sub/a.go") {
		t.Fatal("* must not cross /")
	}

	recursive, err := CompilePattern("docs/**")
	if err != nil {
		t.Fatal(err)
	}
	if !recursive.Match("docs/a/b.md") {
		t.Fatal("** must cross /")
	}

	anyDepth, err := CompilePattern("**/*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"README.md", "docs/a.md", "docs/x/y.md"} {
		if !anyDepth.Match(p) {
			t.Fatalf("**/ must match zero or more directories: %q", p)
		}
	}

	zeroDir, err := CompilePattern("**/a.go")
	if err != nil {
		t.Fatal(err)
	}
	if !zeroDir.Match("a.go") || !zeroDir.Match("x/a.go") || !zeroDir.Match("x/y/a.go") {
		t.Fatalf("**/ must match zero layers: %q %q %q", "a.go", "x/a.go", "x/y/a.go")
	}

	question, err := CompilePattern("a?b.go")
	if err != nil {
		t.Fatal(err)
	}
	if !question.Match("axb.go") || question.Match("a/b.go") {
		t.Fatal("? must match exactly one non-slash character")
	}

	if _, err := CompilePattern(""); err == nil {
		t.Fatal("empty pattern must be an error")
	}
}

func TestLocatorPrecedence(t *testing.T) {
	idx := Index{
		"src/":            {Code: "root"},
		"src/lib/":        {Code: "lib"},
		"src/lib/main.go": {Code: "main"},
		"src/lib/**":      {Code: "glob"},
		"pkg/**":          {Code: "pkg"},
		"pkg/pay/**":      {Code: "pay"},
	}
	loc, err := NewLocator(idx)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"src/lib/main.go":  "main", // exact file beats directory and glob
		"src/lib/new.go":   "lib",  // longest directory prefix beats glob
		"src/library/a.go": "root",
		"pkg/pay/x.go":     "pay", // glob literal specificity
		"pkg/x.go":         "pkg",
	} {
		m, ok := loc.Locate(path)
		if !ok || m.Code != want {
			t.Errorf("Locate(%q) = %+v, %v; want %q", path, m, ok, want)
		}
		key, km, kok := loc.LocateKey(path)
		if !kok || km.Code != want {
			t.Errorf("LocateKey(%q) = %q, %+v, %v; want code %q", path, key, km, kok, want)
		}
	}

	if _, ok := loc.Locate("../x"); ok {
		t.Fatal("non-RepoPath must not match")
	}
	if _, ok := loc.Locate(""); ok {
		t.Fatal("empty path must not match")
	}
	if _, _, ok := loc.LocateKey("../x"); ok {
		t.Fatal("LocateKey must reject non-RepoPath")
	}

	key, m, ok := loc.LocateKey("pkg/pay/x.go")
	if !ok || key != "pkg/pay/**" || m.Code != "pay" {
		t.Fatalf("LocateKey glob key = %q, %+v, %v", key, m, ok)
	}
}

func TestLocatorGlobTieBreaks(t *testing.T) {
	// Same literal count and length: lexicographically smaller pattern wins.
	loc, err := NewLocator(Index{
		"a?b": {Code: "question"},
		"a*b": {Code: "star"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m, ok := loc.Locate("axb")
	if !ok || m.Code != "star" {
		t.Fatalf("tie-break should prefer lexicographically smaller pattern, got %+v %v", m, ok)
	}
}

func TestNewLocatorRejectsEmptyKey(t *testing.T) {
	if _, err := NewLocator(Index{"": {Code: "x"}}); err == nil {
		t.Fatal("empty index key must fail compilation")
	}
}
