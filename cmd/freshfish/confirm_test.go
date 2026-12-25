package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"freshfish/internal/graph"
)

// boundNoGraph extends the shared fixture with a second code that has both a
// doc and a test binding. code.no's owned prefixes drop docs/ so its bound doc
// docs/no.md is not itself an owned file (needed for the closure test). The
// .freshfish/ prefix stays to exercise confirmation-file exclusion.
func boundNoGraph(t *testing.T) {
	t.Helper()
	newGraph(t)
	no := `{"kind":"code","summary":"blocking command","entry":"false","verify":"always fails","paths":["cmd/no/",".freshfish/"],"command":["false"],"docs":["docs/no.md"],"tests":["cmd/no/x_test.go"]}`
	if err := os.WriteFile(".freshfish/nodes/code.no.json", []byte(no), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("cmd/no", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("docs/no.md", []byte("# no\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("cmd/no/x_test.go", []byte("package no\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rebuildIndex(t)
}

func rebuildIndex(t *testing.T) {
	t.Helper()
	var out, stderr bytes.Buffer
	if code := run([]string{"index"}, &out, &stderr); code != 0 {
		t.Fatalf("index: %d, %q", code, stderr.String())
	}
	if err := os.WriteFile(".freshfish/paths.json", out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func digestFor(t *testing.T, files []string, codes ...string) map[string]string {
	t.Helper()
	s := testStore(t)
	idx, err := s.Index()
	if err != nil {
		t.Fatal(err)
	}
	loc, err := graph.NewLocator(idx)
	if err != nil {
		t.Fatal(err)
	}
	depends, err := s.Depends()
	if err != nil {
		t.Fatal(err)
	}
	docs, tests, err := s.Bindings()
	if err != nil {
		t.Fatal(err)
	}
	digests, err := computeDigests(files, loc, depends, reviewBindings(docs, tests), codes)
	if err != nil {
		t.Fatal(err)
	}
	return digests
}

func TestConfirmWritesPerCodeRecords(t *testing.T) {
	newGraph(t)
	files := []string{"docs/ok.md", "cmd/ok/x_test.go", "cmd/ok/new.go"}
	var out, stderr bytes.Buffer
	if code := runConfirmWith(testStore(t), &out, &stderr, files, "abc123", []string{"code.ok"}); code != 0 {
		t.Fatalf("confirm: %d, %q, %q", code, out.String(), stderr.String())
	}
	if !strings.Contains(out.String(), `"confirmed":["code.ok"]`) {
		t.Fatalf("unexpected confirm output: %q", out.String())
	}
	rec, ok, err := readConfirmation("code.ok")
	if err != nil || !ok {
		t.Fatalf("record: ok=%v err=%v", ok, err)
	}
	if rec.Version != 1 || rec.Commit != "abc123" || rec.Digest == "" || rec.ConfirmedAt == "" {
		t.Fatalf("unexpected record: %+v", rec)
	}
	if !strings.HasPrefix(rec.Digest, "sha256:") {
		t.Fatalf("digest must be sha256 prefixed: %q", rec.Digest)
	}
	entries, err := os.ReadDir(confirmationsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "code.ok.json" {
		t.Fatalf("expected exactly code.ok.json, got %v", entries)
	}

	out.Reset()
	stderr.Reset()
	if code := runVerifyWith(testStore(t), &out, &stderr, files); code != 0 {
		t.Fatalf("verify after confirm: %d, %q, %q", code, out.String(), stderr.String())
	}
	if !strings.Contains(out.String(), `"checked":1`) {
		t.Fatalf("verify report: %q", out.String())
	}
}

func TestConfirmRequiresCodeIDs(t *testing.T) {
	newGraph(t)
	files := []string{"docs/ok.md"}
	for _, codes := range [][]string{
		nil,
		{"module.ok"},
		{"code.missing"},
		{"code.ok", "module.ok"},
	} {
		var out, stderr bytes.Buffer
		if code := runConfirmWith(testStore(t), &out, &stderr, files, "head", codes); code != 2 {
			t.Fatalf("codes=%v: expected exit 2, got %d (%q)", codes, code, stderr.String())
		}
	}
	if _, err := os.Stat(confirmationsDir); !os.IsNotExist(err) {
		t.Fatalf("no confirmation file may be written on invalid args, stat err=%v", err)
	}

	// Arity: the CLI rejects a bare confirm before opening the graph.
	var out, stderr bytes.Buffer
	if code := run([]string{"confirm"}, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "usage") {
		t.Fatalf("bare confirm: %d, %q", code, stderr.String())
	}
}

func TestVerifyMissingAndDigestChange(t *testing.T) {
	newGraph(t)
	files := []string{"docs/ok.md", "cmd/ok/x_test.go"}
	var out, stderr bytes.Buffer
	if code := runVerifyWith(testStore(t), &out, &stderr, files); code != 1 {
		t.Fatalf("missing: expected 1, got %d: %q", code, out.String())
	}
	if !strings.Contains(out.String(), `"checked":1`) || !strings.Contains(out.String(), `"reason":"missing confirmation"`) {
		t.Fatalf("missing report: %q", out.String())
	}
	if !strings.Contains(stderr.String(), "code.ok: missing confirmation; run freshfish confirm code.ok") {
		t.Fatalf("stderr hint: %q", stderr.String())
	}

	out.Reset()
	stderr.Reset()
	if code := runConfirmWith(testStore(t), &out, &stderr, files, "abc", []string{"code.ok"}); code != 0 {
		t.Fatalf("confirm: %d, %q", code, stderr.String())
	}

	// Changing a bound doc invalidates the digest.
	if err := os.WriteFile("docs/ok.md", []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if code := runVerifyWith(testStore(t), &out, &stderr, files); code != 1 ||
		!strings.Contains(out.String(), `"reason":"digest changed"`) {
		t.Fatalf("doc change: %d, %q", code, out.String())
	}

	// A deleted bound file is skipped while hashing, but the digest still drifts.
	if err := os.WriteFile("docs/ok.md", []byte("# ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("cmd/ok/x_test.go"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if code := runVerifyWith(testStore(t), &out, &stderr, files); code != 1 ||
		!strings.Contains(out.String(), "digest changed") {
		t.Fatalf("deleted bound file must change digest without hard failure: %d, %q, %q", code, out.String(), stderr.String())
	}
}

func TestDigestIncludesDependencyClosure(t *testing.T) {
	boundNoGraph(t)
	// B = code.ok depends on A = code.no.
	ok := `{"kind":"code","summary":"passing command","entry":"true","verify":"always passes","paths":["cmd/ok/"],"command":["true"],"docs":["docs/ok.md"],"tests":["cmd/ok/x_test.go"],"dependsOn":["code.no"]}`
	if err := os.WriteFile(".freshfish/nodes/code.ok.json", []byte(ok), 0o644); err != nil {
		t.Fatal(err)
	}
	rebuildIndex(t)

	files := []string{
		"cmd/ok/new.go", "cmd/no/a.go",
		"docs/ok.md", "cmd/ok/x_test.go",
		"docs/no.md", "cmd/no/x_test.go",
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("orig\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	base := digestFor(t, files, "code.ok")["code.ok"]

	// A's owned source file is in B's dependency closure.
	if err := os.WriteFile("cmd/no/a.go", []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := digestFor(t, files, "code.ok")["code.ok"]; got == base {
		t.Fatal("changing a dependency's owned file must change B digest")
	}
	if err := os.WriteFile("cmd/no/a.go", []byte("orig\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A's own bound doc is not part of B's bindings and docs/no.md is not
	// owned by A, so it must not affect B's digest.
	if err := os.WriteFile("docs/no.md", []byte("# A doc changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := digestFor(t, files, "code.ok")["code.ok"]; got != base {
		t.Fatalf("A bound doc must not change B digest: %s vs %s", got, base)
	}

	// B's own bound doc still matters.
	if err := os.WriteFile("docs/ok.md", []byte("# B doc changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := digestFor(t, files, "code.ok")["code.ok"]; got == base {
		t.Fatal("changing B own bound doc must change B digest")
	}
}

func TestDigestClosureIsCycleSafe(t *testing.T) {
	newGraph(t)
	s := testStore(t)
	idx, err := s.Index()
	if err != nil {
		t.Fatal(err)
	}
	loc, err := graph.NewLocator(idx)
	if err != nil {
		t.Fatal(err)
	}
	depends := map[string][]string{
		"code.ok": {"code.no"},
		"code.no": {"code.ok"},
	}
	digests, err := computeDigests(nil, loc, depends, nil, []string{"code.ok", "code.no"})
	if err != nil {
		t.Fatal(err)
	}
	if len(digests) != 2 {
		t.Fatalf("cycle closure must terminate and cover both codes: %v", digests)
	}
}

func TestConfirmationFilesExcludedFromChangesAndDigest(t *testing.T) {
	// Git change sets exclude the whole confirmations prefix, both staged and
	// untracked.
	newGitGraph(t)
	if err := os.MkdirAll(confirmationsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(confirmationsDir, "code.ok.json")
	if err := os.WriteFile(staged, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", staged)
	got, err := gitStaged(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range got {
		if isConfirmationPath(p) {
			t.Fatalf("staged confirmation must be filtered: %v", got)
		}
	}

	untracked := filepath.Join(confirmationsDir, "code.no.json")
	if err := os.WriteFile(untracked, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := gitChanged(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range changed {
		if isConfirmationPath(p) {
			t.Fatalf("changed confirmation must be filtered: %v", changed)
		}
	}

	// Digest computation never hashes confirmation records even when they
	// are located to an owned prefix.
	boundNoGraph(t)
	files := []string{
		"cmd/no/a.go", "docs/no.md", "cmd/no/x_test.go",
		filepath.Join(confirmationsDir, "code.no.json"),
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before := digestFor(t, files, "code.no")["code.no"]
	if err := os.WriteFile(filepath.Join(confirmationsDir, "code.no.json"), []byte("different\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	after := digestFor(t, files, "code.no")["code.no"]
	if before != after {
		t.Fatalf("confirmation record must not affect digest: %s vs %s", before, after)
	}
}

func TestVerifyRejectsMalformedRecord(t *testing.T) {
	bad := map[string]string{
		"wrong version":    `{"version":2,"commit":"x","confirmedAt":"t","digest":"sha256:` + strings.Repeat("a", 64) + `"}`,
		"unknown field":    `{"version":1,"commit":"x","confirmedAt":"t","digest":"sha256:` + strings.Repeat("a", 64) + `","extra":1}`,
		"trailing content": `{"version":1,"digest":"sha256:` + strings.Repeat("a", 64) + `"} {}`,
		"missing digest":   `{"version":1,"commit":"x","confirmedAt":"t"}`,
		"bad prefix":       `{"version":1,"digest":"md5:` + strings.Repeat("a", 64) + `"}`,
		"short hex":        `{"version":1,"digest":"sha256:abc"}`,
		"not json":         `not json`,
	}
	for name, body := range bad {
		t.Run(name, func(t *testing.T) {
			newGitGraph(t)
			if err := os.MkdirAll(confirmationsDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(confirmationPath("code.ok"), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}

			var out, stderr bytes.Buffer
			if code := runVerify(context.Background(), testStore(t), &out, &stderr); code != 2 {
				t.Fatalf("verify malformed: expected 2, got %d, out=%q err=%q", code, out.String(), stderr.String())
			}

			// docs and tests gates must also fail closed with exit 2.
			for _, run := range []func(context.Context, graph.Store, *bytes.Buffer, *bytes.Buffer) int{
				func(ctx context.Context, s graph.Store, o, e *bytes.Buffer) int {
					return runDocsWith(ctx, s, o, e, "HEAD",
						func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil },
						confirmedByRecords)
				},
				func(ctx context.Context, s graph.Store, o, e *bytes.Buffer) int {
					return runTestsWith(ctx, s, o, e, "HEAD",
						func(context.Context, string) ([]string, error) { return []string{"cmd/ok/new.go"}, nil },
						confirmedByRecords)
				},
			} {
				o, e := &bytes.Buffer{}, &bytes.Buffer{}
				if code := run(context.Background(), testStore(t), o, e); code != 2 {
					t.Fatalf("gate malformed record: expected 2, got %d, out=%q err=%q", code, o.String(), e.String())
				}
			}
		})
	}
}

func TestConfirmedByRecords(t *testing.T) {
	newGitGraph(t)
	ctx := context.Background()
	files, err := gitFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	head, err := gitHead(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := runConfirmWith(testStore(t), &out, &stderr, files, head, []string{"code.ok"}); code != 0 {
		t.Fatalf("confirm: %d, %q", code, stderr.String())
	}

	changed := func(context.Context, string) ([]string, error) {
		return []string{"cmd/ok/new.go"}, nil
	}
	scope, code := loadChangeScope(ctx, testStore(t), &stderr, "HEAD", changed)
	if code != 0 {
		t.Fatalf("scope: %d, %q", code, stderr.String())
	}
	state, err := confirmedByRecords(ctx, testStore(t), scope)
	if err != nil {
		t.Fatal(err)
	}
	if !state["code.ok"] {
		t.Fatal("unchanged state must be confirmed")
	}

	if err := os.WriteFile("cmd/ok/new.go", []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	scope, code = loadChangeScope(ctx, testStore(t), &stderr, "HEAD", changed)
	if code != 0 {
		t.Fatalf("scope after edit: %d, %q", code, stderr.String())
	}
	state, err = confirmedByRecords(ctx, testStore(t), scope)
	if err != nil {
		t.Fatal(err)
	}
	if state["code.ok"] {
		t.Fatal("source change must make confirmation stale")
	}
}

// Ensure the JSON shape of a written record is exactly the documented schema.
func TestConfirmationRecordSchema(t *testing.T) {
	newGraph(t)
	if code := runConfirmWith(testStore(t), &bytes.Buffer{}, &bytes.Buffer{},
		[]string{"docs/ok.md"}, "head", []string{"code.ok"}); code != 0 {
		t.Fatalf("confirm failed: %d", code)
	}
	b, err := os.ReadFile(confirmationPath("code.ok"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"version": true, "commit": true, "confirmedAt": true, "digest": true}
	if len(raw) != len(want) {
		t.Fatalf("unexpected keys: %v", raw)
	}
	for k := range raw {
		if !want[k] {
			t.Fatalf("unknown key %q", k)
		}
	}
}
