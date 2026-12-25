package main

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
)

func loadTestScope(t *testing.T, changed []string) changeScope {
	t.Helper()
	newGraph(t)
	var stderr bytes.Buffer
	scope, code := loadChangeScope(context.Background(), testStore(t), &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return changed, nil })
	if code != 0 {
		t.Fatalf("loadChangeScope: %d, %q", code, stderr.String())
	}
	return scope
}

// TestChangeScopeV2Classification covers the priority order: a bound doc is
// changedDocs even when it is owned by another code, a bound test is
// changedTests, an owned but unbound *_test.go is an ordinary source change,
// and an unowned file is classified nowhere.
func TestChangeScopeV2Classification(t *testing.T) {
	for _, tc := range []struct {
		name      string
		changed   []string
		wantFiles map[string][]string
		wantDocs  map[string][]string
		wantTests map[string][]string
	}{
		{
			name:      "source",
			changed:   []string{"cmd/ok/new.go"},
			wantFiles: map[string][]string{"code.ok": {"cmd/ok/new.go"}},
			wantDocs:  map[string][]string{},
			wantTests: map[string][]string{},
		},
		{
			name:      "bound doc",
			changed:   []string{"docs/ok.md"},
			wantFiles: map[string][]string{},
			wantDocs:  map[string][]string{"code.ok": {"docs/ok.md"}},
			wantTests: map[string][]string{},
		},
		{
			name:      "bound test",
			changed:   []string{"cmd/ok/x_test.go"},
			wantFiles: map[string][]string{},
			wantDocs:  map[string][]string{},
			wantTests: map[string][]string{"code.ok": {"cmd/ok/x_test.go"}},
		},
		{
			name:      "owned unbound test is source change",
			changed:   []string{"cmd/ok/extra_test.go"},
			wantFiles: map[string][]string{"code.ok": {"cmd/ok/extra_test.go"}},
			wantDocs:  map[string][]string{},
			wantTests: map[string][]string{},
		},
		{
			name:      "unowned",
			changed:   []string{"internal/x.go"},
			wantFiles: map[string][]string{},
			wantDocs:  map[string][]string{},
			wantTests: map[string][]string{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := loadTestScope(t, tc.changed)
			if scope.Changed != len(tc.changed) {
				t.Fatalf("Changed = %d, want %d", scope.Changed, len(tc.changed))
			}
			if !reflect.DeepEqual(scope.ChangedFiles, tc.wantFiles) {
				t.Fatalf("ChangedFiles = %v, want %v", scope.ChangedFiles, tc.wantFiles)
			}
			if !reflect.DeepEqual(scope.ChangedDocs, tc.wantDocs) {
				t.Fatalf("ChangedDocs = %v, want %v", scope.ChangedDocs, tc.wantDocs)
			}
			if !reflect.DeepEqual(scope.ChangedTests, tc.wantTests) {
				t.Fatalf("ChangedTests = %v, want %v", scope.ChangedTests, tc.wantTests)
			}
		})
	}
}

// A file bound as a doc by more than one code is recorded for every binding
// code and never falls through to test or ownership classification.
func TestChangeScopeV2DocBoundByMultipleCodes(t *testing.T) {
	newGraph(t)
	rewriteCodeNo(t, []string{"docs/ok.md"}, nil, nil)
	var stderr bytes.Buffer
	scope, code := loadChangeScope(context.Background(), testStore(t), &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"docs/ok.md"}, nil })
	if code != 0 {
		t.Fatalf("loadChangeScope: %d, %q", code, stderr.String())
	}
	want := map[string][]string{
		"code.ok": {"docs/ok.md"},
		"code.no": {"docs/ok.md"},
	}
	if !reflect.DeepEqual(scope.ChangedDocs, want) {
		t.Fatalf("ChangedDocs = %v, want %v", scope.ChangedDocs, want)
	}
	if len(scope.ChangedFiles) != 0 || len(scope.ChangedTests) != 0 {
		t.Fatalf("doc binding must not fall through: files=%v tests=%v", scope.ChangedFiles, scope.ChangedTests)
	}
}

// TestChangeScopeImpactPropagation covers direct and transitive reverse
// dependency edges, cycle termination (a seed is never its own impactedBy),
// sorted deduped seeds, and the rule that doc/test changes do not propagate.
func TestChangeScopeImpactPropagation(t *testing.T) {
	depends := map[string][]string{
		"code.b": {"code.a"},
		"code.c": {"code.b"},
		"code.d": {"code.a"},
		"code.a": {"code.d"},
	}
	changed := map[string][]string{
		"code.a": {"a.go"},
	}
	got := computeImpactedBy(changed, depends)
	want := map[string][]string{
		"code.b": {"code.a"},
		"code.c": {"code.a"},
		"code.d": {"code.a"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("impacted = %v, want %v", got, want)
	}
	if _, self := got["code.a"]; self {
		t.Fatalf("cycle must not list the seed in its own impactedBy: %v", got["code.a"])
	}

	// Multiple seeds reaching one downstream code are sorted and deduped.
	multi := computeImpactedBy(
		map[string][]string{"code.a2": {"a2.go"}, "code.a1": {"a1.go"}},
		map[string][]string{"code.b": {"code.a2", "code.a1"}},
	)
	if !reflect.DeepEqual(multi["code.b"], []string{"code.a1", "code.a2"}) {
		t.Fatalf("multi-seed impactedBy = %v", multi["code.b"])
	}

	// Only direct source changes seed propagation.
	newGraph(t)
	rewriteCodeNo(t, nil, nil, []string{"code.ok"})
	var stderr bytes.Buffer
	scope, code := loadChangeScope(context.Background(), testStore(t), &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"docs/ok.md"}, nil })
	if code != 0 {
		t.Fatalf("loadChangeScope: %d, %q", code, stderr.String())
	}
	if len(scope.ImpactedBy) != 0 {
		t.Fatalf("doc-only change must not propagate: %v", scope.ImpactedBy)
	}

	// Integration: code.ok source change impacts its dependent code.no.
	scope, code = loadChangeScope(context.Background(), testStore(t), &stderr, "HEAD",
		func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil })
	if code != 0 {
		t.Fatalf("loadChangeScope source: %d, %q", code, stderr.String())
	}
	if !reflect.DeepEqual(scope.ImpactedBy["code.no"], []string{"code.ok"}) {
		t.Fatalf("impactedBy[code.no] = %v, want [code.ok]", scope.ImpactedBy["code.no"])
	}
}

func writeBaseRefConfig(t *testing.T, baseRef string) {
	t.Helper()
	if err := os.WriteFile(".freshfish/config.json",
		[]byte(`{"baseRef":"`+baseRef+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestResolveBaseAuto verifies FRESHFISH_BASE precedence, whitespace-only
// env being treated as unset, upstream resolution, config.baseRef fallback
// and the hard error when nothing is available.
func TestResolveBaseAuto(t *testing.T) {
	ctx := context.Background()

	t.Run("non-auto passthrough", func(t *testing.T) {
		newGraph(t)
		got, err := resolveBase(ctx, testStore(t), "HEAD")
		if err != nil || got != "HEAD" {
			t.Fatalf("resolveBase HEAD = %q, %v", got, err)
		}
	})

	t.Run("env wins over upstream and config", func(t *testing.T) {
		newGitGraph(t)
		runGit(t, "branch", "base")
		runGit(t, "branch", "--set-upstream-to=base")
		writeBaseRefConfig(t, "cfg-ref")
		t.Setenv("FRESHFISH_BASE", "env-ref")
		got, err := resolveBase(ctx, testStore(t), "--auto")
		if err != nil || got != "env-ref" {
			t.Fatalf("got %q, %v", got, err)
		}
	})

	t.Run("blank env falls through to upstream", func(t *testing.T) {
		newGitGraph(t)
		runGit(t, "branch", "base")
		runGit(t, "branch", "--set-upstream-to=base")
		writeBaseRefConfig(t, "cfg-ref")
		t.Setenv("FRESHFISH_BASE", "   ")
		got, err := resolveBase(ctx, testStore(t), "--auto")
		if err != nil || got != "base" {
			t.Fatalf("got %q, %v", got, err)
		}
	})

	t.Run("upstream preferred over config", func(t *testing.T) {
		newGitGraph(t)
		runGit(t, "branch", "base")
		runGit(t, "branch", "--set-upstream-to=base")
		writeBaseRefConfig(t, "cfg-ref")
		t.Setenv("FRESHFISH_BASE", "")
		got, err := resolveBase(ctx, testStore(t), "--auto")
		if err != nil || got != "base" {
			t.Fatalf("got %q, %v", got, err)
		}
	})

	t.Run("config baseRef fallback", func(t *testing.T) {
		newGraph(t)
		writeBaseRefConfig(t, "cfg-ref")
		t.Setenv("FRESHFISH_BASE", "")
		got, err := resolveBase(ctx, testStore(t), "--auto")
		if err != nil || got != "cfg-ref" {
			t.Fatalf("got %q, %v", got, err)
		}
	})

	t.Run("config baseRef trimmed", func(t *testing.T) {
		newGraph(t)
		if err := os.WriteFile(".freshfish/config.json",
			[]byte(`{"baseRef":"  cfg-ref  "}`), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("FRESHFISH_BASE", "")
		got, err := resolveBase(ctx, testStore(t), "--auto")
		if err != nil || got != "cfg-ref" {
			t.Fatalf("got %q, %v", got, err)
		}
	})

	t.Run("nothing available errors", func(t *testing.T) {
		newGraph(t)
		t.Setenv("FRESHFISH_BASE", "")
		_, err := resolveBase(ctx, testStore(t), "--auto")
		if err == nil || !strings.Contains(err.Error(), "no base") {
			t.Fatalf("expected no-base error, got %v", err)
		}
	})

	t.Run("invalid config errors", func(t *testing.T) {
		newGraph(t)
		if err := os.WriteFile(".freshfish/config.json", []byte(`{"baseRef":123}`), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("FRESHFISH_BASE", "")
		if _, err := resolveBase(ctx, testStore(t), "--auto"); err == nil {
			t.Fatal("malformed config must surface as an error")
		}
	})
}

// TestLoadChangeScopeAutoResolvesAndReportsBase verifies --auto resolution
// writes the resolved ref into report.Base and that invalid bases exit 2.
func TestLoadChangeScopeAutoAndInvalidBase(t *testing.T) {
	ctx := context.Background()

	t.Run("auto resolved base reported", func(t *testing.T) {
		newGraph(t)
		writeBaseRefConfig(t, "cfg-ref")
		t.Setenv("FRESHFISH_BASE", "")
		var stderr bytes.Buffer
		scope, code := loadChangeScope(ctx, testStore(t), &stderr, "--auto",
			func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil })
		if code != 0 {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
		if scope.Base != "cfg-ref" {
			t.Fatalf("Base = %q, want cfg-ref", scope.Base)
		}
	})

	for _, base := range []string{"", "-x", "--unknown"} {
		t.Run("invalid "+base, func(t *testing.T) {
			newGraph(t)
			var stderr bytes.Buffer
			_, code := loadChangeScope(ctx, testStore(t), &stderr, base,
				func(context.Context, string) ([]string, error) { return nil, nil })
			if code != 2 {
				t.Fatalf("base %q: exit %d, stderr %q", base, code, stderr.String())
			}
		})
	}

	t.Run("staged stays literal", func(t *testing.T) {
		newGraph(t)
		var stderr bytes.Buffer
		scope, code := loadChangeScope(ctx, testStore(t), &stderr, "--staged",
			func(context.Context, string) ([]string, error) { return []string{"docs/ok.md"}, nil })
		if code != 0 || scope.Base != "--staged" {
			t.Fatalf("code=%d base=%q stderr=%q", code, scope.Base, stderr.String())
		}
	})
}

func TestStagedExcludesConfirmations(t *testing.T) {
	newGitGraph(t)
	if err := os.MkdirAll(confirmationsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := confirmationPath("code.ok")
	if err := os.WriteFile(record, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", record)
	got, err := gitStaged(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("staged confirmation record must be excluded: %v", got)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"docs", "--staged"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"reviews":[]`) {
		t.Fatalf("docs --staged: %d, %q, %q", code, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"tests", "--staged"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"reviews":[]`) {
		t.Fatalf("tests --staged: %d, %q, %q", code, out.String(), stderr.String())
	}
}
