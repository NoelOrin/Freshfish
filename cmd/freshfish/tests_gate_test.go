package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// TestTestsReviewGate mirrors the docs gate: a code change reminds the agent to
// review the bound tests and blocks until the review is confirmed.
func TestTestsReviewGate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed []string
		out     string
		want    int
	}{
		{"code-only", []string{"cmd/ok/new.go"}, `"confirmed":false`, 1},
		{"code-and-test", []string{"cmd/ok/new.go", "cmd/ok/x_test.go"}, `"confirmed":false`, 1},
		{"test-only", []string{"cmd/ok/x_test.go"}, `"changedTests":["cmd/ok/x_test.go"]`, 1},
		{"doc-only", []string{"docs/ok.md"}, `"reviews":[]`, 0},
		{"unowned", []string{"internal/x.go"}, `"reviews":[]`, 0},
		{"code-without-tests", []string{"cmd/no/new.go"}, `"reviews":[]`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newGraph(t)
			var out, stderr bytes.Buffer
			code := runTestsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
				func(context.Context, string) ([]string, error) { return tc.changed, nil }, confirmState(false))
			if code != tc.want || !strings.Contains(out.String(), tc.out) {
				t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}

func TestTestsPassesAfterConfirm(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	code := runTestsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil }, confirmState(true))
	if code != 0 || !strings.Contains(out.String(), `"confirmed":true`) || stderr.Len() != 0 {
		t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
	if !strings.Contains(out.String(), `"tests":["cmd/ok/x_test.go"]`) {
		t.Fatalf("review must list bound tests: %q", out.String())
	}
}

func TestTestsReviewIncludesModuleKnowledge(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	code := runTestsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil }, confirmState(false))
	if code != 1 {
		t.Fatalf("exit %d: %q", code, stderr.String())
	}
	for _, want := range []string{`"code":"code.ok"`, `"changedFiles":["cmd/ok/new.go"]`, `"tests":["cmd/ok/x_test.go"]`, `"id":"module.ok"`, `"confirmed":false`} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s in %q", want, out.String())
		}
	}
	for _, want := range []string{"请复核对应测试", "module module.ok", "duty=pass", "boundary=nothing", "freshfish confirm"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("missing reminder %s in %q", want, stderr.String())
		}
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

// An owned but unbound *_test.go is no longer special-cased: it is classified
// as a direct source change and therefore blocks the bound-tests review.
func TestOwnedUnboundTestFileIsSourceChange(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	code := runTestsWith(context.Background(), testStore(t), &out, &stderr, "HEAD",
		func(context.Context, string) ([]string, error) {
			return []string{"cmd/ok/extra_test.go"}, nil
		}, confirmState(false))
	if code != 1 {
		t.Fatalf("exit %d, out %q, stderr %q", code, out.String(), stderr.String())
	}
	if !strings.Contains(out.String(), `"changedFiles":["cmd/ok/extra_test.go"]`) {
		t.Fatalf("owned unbound test must be a source change: %q", out.String())
	}
	if !strings.Contains(out.String(), `"changedTests":[]`) {
		t.Fatalf("unbound test must not be listed as changedTests: %q", out.String())
	}
}
