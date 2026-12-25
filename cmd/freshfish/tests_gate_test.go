package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestTestsViolations(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed []string
		want    int
		out     string
	}{
		{"code-only", []string{"cmd/ok/new.go"}, 1, `"tests":["cmd/ok/x_test.go"]`},
		{"synced", []string{"cmd/ok/new.go", "cmd/ok/x_test.go"}, 0, `"violations":[]`},
		{"test-only", []string{"cmd/ok/x_test.go"}, 0, `"violations":[]`},
		{"doc-only", []string{"docs/ok.md"}, 0, `"violations":[]`},
		{"unowned", []string{"internal/x.go"}, 0, `"violations":[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newGraph(t)
			var out, stderr bytes.Buffer
			code := runTestsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
				func(context.Context, string) ([]string, error) { return tc.changed, nil })
			if code != tc.want || !strings.Contains(out.String(), tc.out) {
				t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}

func TestTestsUsage(t *testing.T) {
	for _, args := range [][]string{{"tests"}, {"tests", "HEAD", "extra"}} {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "usage") {
			t.Fatalf("%v: %d, %q", args, code, stderr.String())
		}
	}
}

func TestTestsSkipsUnboundTestFiles(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	code := runTestsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
		func(context.Context, string) ([]string, error) {
			return []string{"cmd/ok/extra_test.go"}, nil
		})
	if code != 0 || !strings.Contains(out.String(), `"violations":[]`) {
		t.Fatalf("unbound test file should be skipped: %d, %q, %q", code, out.String(), stderr.String())
	}
}
