package route

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const header = "## Context routes\n\n| Path | Lessons | Style | Contract |\n| --- | --- | --- | --- |\n"
const row = "| pkg/app | LESSONS.md | STYLE.md | CONTRACT.md |\n"

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoad(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"AGENTS.md": header + "| pkg/app | absent.md | absent.md | absent.md |\n" + "| pkg/app/sub | LESSONS.md | STYLE.md | CONTRACT.md |\n", "LESSONS.md": "lessons", "STYLE.md": "style", "CONTRACT.md": "contract"})
	got, err := Load(root, "pkg/app/sub/new.go")
	want := []Document{{"LESSONS.md", "lessons"}, {"STYLE.md", "style"}, {"CONTRACT.md", "contract"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Load = %#v, %v", got, err)
	}
	if got, err := Load(root, "pkg/appx/x.go"); len(got) != 0 || !errors.Is(err, ErrNoMatch) {
		t.Fatalf("Load = %#v, %v; want no match", got, err)
	}
}

func TestLoadInvalid(t *testing.T) {
	for _, tc := range []struct {
		name, table, target string
		link                bool
	}{
		{"duplicate", header + row + row, "pkg/app", false},
		{"escape target", header + row, "../pkg/app", false},
		{"escape document", header + "| pkg/app | ../LESSONS.md | STYLE.md | CONTRACT.md |\n", "pkg/app", false},
		{"missing document", header + row, "pkg/app", false},
		{"missing section", "# Agent\n", "pkg/app", false},
		{"outside symlink", header + row, "pkg/app", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"AGENTS.md": tc.table, "LESSONS.md": "lessons", "STYLE.md": "style"})
			if tc.link {
				outside := t.TempDir()
				writeFiles(t, outside, map[string]string{"private.md": "not context"})
				if err := os.Symlink(filepath.Join(outside, "private.md"), filepath.Join(root, "CONTRACT.md")); err != nil {
					t.Fatal(err)
				}
			} else if tc.name != "missing document" {
				writeFiles(t, root, map[string]string{"CONTRACT.md": "contract"})
			}
			if got, err := Load(root, tc.target); len(got) != 0 || err == nil || errors.Is(err, ErrNoMatch) {
				t.Fatalf("Load = %#v, %v; want configuration/input error", got, err)
			}
		})
	}
}

func TestLoadRejectsTargetOutsideRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "repo")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, root, map[string]string{
		"AGENTS.md":  header + "| app | LESSONS.md | STYLE.md | CONTRACT.md |\n",
		"LESSONS.md": "lessons", "STYLE.md": "style", "CONTRACT.md": "contract",
	})
	if err := os.Symlink("..", filepath.Join(root, "app")); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"app", "app/not-created.go"} {
		if got, err := Load(root, target); len(got) != 0 || err == nil || errors.Is(err, ErrNoMatch) {
			t.Fatalf("Load(%q) = %#v, %v; want invalid target", target, got, err)
		}
	}
}
