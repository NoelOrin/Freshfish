package guard

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example.test/guard\n\ngo 1.24.0\n"
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCheck(t *testing.T) {
	dir := fixture(t, map[string]string{
		"a.go": "package sample\nimport re \"regexp\"\nvar a = (re.MustCompile)(`a`)\nvar b = []any{re.MustCompile(`b`)}\nfunc f() { re.MustCompile(`c`) }\nvar fn = func() { re.MustCompile(`d`) }\n",
		"b.go": "package sample\nimport . \"regexp\"\nvar c = MustCompile(`x`)\nfunc compile() any { r, _ := Compile(`y`); return r }\n",
		"c.go": "package sample\nimport \"regexp\"\nvar d, err = regexp.Compile(`a`)\n",
		"d.go": "package sample\ntype compiler struct{}\nfunc (compiler) MustCompile(string) int {return 1}\nvar local compiler\nvar e = local.MustCompile(`a`)\n",
	})
	got, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, d := range got {
		if d.Rule != "no-eager-regexp" || d.Pos.Column < 1 {
			t.Fatalf("bad diagnostic: %+v", d)
		}
		lines = append(lines, fmt.Sprintf("%s:%d", filepath.Base(d.Pos.Filename), d.Pos.Line))
	}
	want := []string{"a.go:3", "a.go:4", "b.go:3", "c.go:3"}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("got %v; want %v", lines, want)
	}
}

func TestCheckBuildAndTests(t *testing.T) {
	dir := fixture(t, map[string]string{
		"a.go":      "package sample\nimport \"regexp\"\nvar a = regexp.MustCompile(`a`)\n",
		"b.go":      "//go:build ignore\n\npackage sample\nimport \"regexp\"\nvar b = regexp.MustCompile(`b`)\n",
		"c_test.go": "package sample\nimport \"regexp\"\nvar c = regexp.MustCompile(`c`)\n",
		"d_test.go": "package sample_test\nimport \"regexp\"\nvar d = regexp.MustCompile(`d`)\n",
	})
	got, err := Check(dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range got {
		names = append(names, filepath.Base(d.Pos.Filename))
	}
	if !reflect.DeepEqual(names, []string{"a.go", "c_test.go", "d_test.go"}) {
		t.Fatalf("unexpected diagnostics: %v", names)
	}
}

func TestCheckInvalidPackage(t *testing.T) {
	good := fixture(t, map[string]string{"a.go": "package sample\n"})
	for _, patterns := range [][]string{{"./absent/..."}, {".", "./absent/..."}} {
		if _, err := Check(good, patterns...); err == nil {
			t.Fatalf("accepted missing package pattern: %v", patterns)
		}
	}
	bad := fixture(t, map[string]string{"a.go": "package sample\nvar a = undefined\n"})
	if _, err := Check(bad); err == nil {
		t.Fatal("accepted invalid package")
	}
}

func TestCheckRejectsBrokenDependency(t *testing.T) {
	dir := fixture(t, map[string]string{"a.go": "package sample\nimport _ \"example.test/guard/dep\"\n"})
	dep := filepath.Join(dir, "dep")
	if err := os.Mkdir(dep, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dep, "bad.go"), []byte("package dep\nvar X = undefined\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(dir, "."); err == nil {
		t.Fatal("accepted a selected package with a broken dependency")
	}
}
