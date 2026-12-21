package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func staleAt(codeAt, docsAt int64) lastChangeFunc {
	return func(_ context.Context, paths []string) (int64, error) {
		for _, p := range paths {
			if strings.HasPrefix(p, "docs") {
				return docsAt, nil
			}
		}
		return codeAt, nil
	}
}

func TestStaleReportIsReportOnly(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	code := runStaleWith(context.Background(), testStore(t), &out, &stderr, staleAt(200, 100))
	if code != 0 || !strings.Contains(out.String(), `"code":"code.ok"`) {
		t.Fatalf("stale: %d, %q, %q", code, out.String(), stderr.String())
	}
}

func TestStaleFreshIsEmpty(t *testing.T) {
	newGraph(t)
	var out, stderr bytes.Buffer
	code := runStaleWith(context.Background(), testStore(t), &out, &stderr, staleAt(100, 100))
	if code != 0 || !strings.Contains(out.String(), `"stale":[]`) {
		t.Fatalf("fresh: %d, %q, %q", code, out.String(), stderr.String())
	}
}
