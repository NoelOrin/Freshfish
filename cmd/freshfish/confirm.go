package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"freshfish/internal/graph"
)

const confirmationsDir = ".freshfish/confirmations"

const digestPrefix = "sha256:"

// confirmation is the per-code review record. Commit and confirmedAt are
// audit metadata only; the digest is the only field used for gate decisions.
type confirmation struct {
	Version     int    `json:"version"`
	Commit      string `json:"commit"`
	ConfirmedAt string `json:"confirmedAt"`
	Digest      string `json:"digest"`
}

type verifyIssue struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

type verifyReport struct {
	Checked int           `json:"checked"`
	Issues  []verifyIssue `json:"issues"`
}

type confirmReport struct {
	Confirmed []string `json:"confirmed"`
}

func confirmationPath(code string) string {
	return filepath.Join(confirmationsDir, code+".json")
}

// isConfirmationPath reports whether p is a generated per-code confirmation
// record. Confirmation files are excluded from change sets and digests so
// confirming a code does not itself move the gate.
func isConfirmationPath(p string) bool {
	return strings.HasPrefix(p, confirmationsDir+"/")
}

// validDigest accepts sha256:<64 lowercase or uppercase hex digits>.
func validDigest(d string) bool {
	if !strings.HasPrefix(d, digestPrefix) {
		return false
	}
	hexPart := strings.TrimPrefix(d, digestPrefix)
	if len(hexPart) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(hexPart)
	return err == nil
}

// readConfirmation reads one record. A missing file returns
// (zero, false, nil). Malformed JSON, unknown fields, trailing bytes, an
// unsupported version or an invalid digest are hard errors so a corrupt
// record never looks like "unconfirmed" or "passed".
func readConfirmation(code string) (confirmation, bool, error) {
	var c confirmation
	name := confirmationPath(code)
	b, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, false, fmt.Errorf("%s: %w", name, err)
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return c, false, fmt.Errorf("%s: trailing data", name)
		}
		return c, false, fmt.Errorf("%s: %w", name, err)
	}
	if c.Version != 1 {
		return c, false, fmt.Errorf("%s: unsupported version %d", name, c.Version)
	}
	if !validDigest(c.Digest) {
		return c, false, fmt.Errorf("%s: invalid digest", name)
	}
	return c, true, nil
}

// writeConfirmation atomically replaces the record for one code.
func writeConfirmation(code string, c confirmation) error {
	if err := os.MkdirAll(confirmationsDir, 0o755); err != nil {
		return err
	}
	body, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(confirmationPath(code), append(body, '\n'), 0o644)
}

// writeAtomic writes via a same-directory temp file, fsync and rename so
// readers never observe a truncated record.
func writeAtomic(name string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(name)
	f, err := os.CreateTemp(dir, ".confirm-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}

// dependencyClosure returns code plus every code reachable through
// dependsOn. A visited set makes dependency cycles terminate.
func dependencyClosure(code string, depends map[string][]string) map[string]bool {
	closure := map[string]bool{code: true}
	queue := []string{code}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, dep := range depends[cur] {
			if !closure[dep] {
				closure[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	return closure
}

// computeDigests hashes, for each requested code, the owned files of that
// code and its transitive dependencies plus the requested code's own bound
// docs and tests. Names are deduplicated and sorted; missing files are
// skipped and confirmation records are never hashed.
func computeDigests(files []string, loc *graph.Locator, depends map[string][]string, bindings map[string][]string, codes []string) (map[string]string, error) {
	out := make(map[string]string, len(codes))
	for _, code := range codes {
		closure := dependencyClosure(code, depends)
		set := map[string]bool{}
		for _, f := range files {
			if isConfirmationPath(f) {
				continue
			}
			if loc == nil {
				continue
			}
			m, ok := loc.Locate(f)
			if ok && closure[m.Code] {
				set[f] = true
			}
		}
		for _, f := range bindings[code] {
			if isConfirmationPath(f) {
				continue
			}
			set[f] = true
		}
		names := make([]string, 0, len(set))
		for f := range set {
			names = append(names, f)
		}
		slices.Sort(names)

		h := sha256.New()
		for _, f := range names {
			b, err := os.ReadFile(f)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return nil, err
			}
			fmt.Fprintf(h, "%s\x00%d\x00", f, len(b))
			h.Write(b)
			h.Write([]byte{0})
		}
		out[code] = digestPrefix + hex.EncodeToString(h.Sum(nil))
	}
	return out, nil
}

// confirmedByRecords compares current digests for the codes in the change
// scope against their per-code confirmation records. A missing record or a
// digest mismatch is false; a corrupt record is an error (exit 2).
func confirmedByRecords(ctx context.Context, s graph.Store, scope changeScope) (map[string]bool, error) {
	files, err := gitFiles(ctx)
	if err != nil {
		return nil, err
	}
	depends, err := s.Depends()
	if err != nil {
		return nil, err
	}
	docs, tests, err := s.Bindings()
	if err != nil {
		return nil, err
	}
	bindings := reviewBindings(docs, tests)

	// Confirm every code touched by the change set: direct source changes,
	// changed bound docs/tests, and downstream codes reached by dependency
	// propagation.
	codeSet := map[string]bool{}
	for _, table := range []map[string][]string{
		scope.ChangedFiles, scope.ChangedDocs, scope.ChangedTests, scope.ImpactedBy,
	} {
		for code := range table {
			codeSet[code] = true
		}
	}
	codes := make([]string, 0, len(codeSet))
	for code := range codeSet {
		codes = append(codes, code)
	}
	slices.Sort(codes)

	digests, err := computeDigests(files, scope.Locate, depends, bindings, codes)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(codes))
	for _, code := range codes {
		rec, ok, err := readConfirmation(code)
		if err != nil {
			return nil, err
		}
		out[code] = ok && rec.Digest == digests[code]
	}
	return out, nil
}

// runConfirm records the current state for each named code.
func runConfirm(ctx context.Context, s graph.Store, stdout, stderr io.Writer, codes []string) int {
	files, err := gitFiles(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	head, err := gitHead(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return runConfirmWith(s, stdout, stderr, files, head, codes)
}

func runConfirmWith(s graph.Store, stdout, stderr io.Writer, files []string, commit string, codes []string) int {
	if len(codes) == 0 {
		fmt.Fprintln(stderr, "usage: freshfish confirm <code>...")
		return 2
	}
	requested := slices.Clone(codes)
	slices.Sort(requested)
	requested = slices.Compact(requested)

	// Validate every argument before writing anything so an invalid code
	// leaves no partial set of records behind.
	for _, code := range requested {
		n, err := s.Node(code)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if n.Kind != "code" {
			fmt.Fprintf(stderr, "%s: not a code node (kind %q)\n", code, n.Kind)
			return 2
		}
	}

	docs, tests, err := s.Bindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	loc, err := graph.NewLocator(idx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	depends, err := s.Depends()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	bindings := reviewBindings(docs, tests)
	digests, err := computeDigests(files, loc, depends, bindings, requested)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	confirmedAt := time.Now().UTC().Format(time.RFC3339)
	for _, code := range requested {
		rec := confirmation{
			Version:     1,
			Commit:      commit,
			ConfirmedAt: confirmedAt,
			Digest:      digests[code],
		}
		if err := writeConfirmation(code, rec); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if err := json.NewEncoder(stdout).Encode(confirmReport{Confirmed: requested}); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return 0
}

// runVerify checks every code with a bound doc or test against its record.
func runVerify(ctx context.Context, s graph.Store, stdout, stderr io.Writer) int {
	files, err := gitFiles(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return runVerifyWith(s, stdout, stderr, files)
}

func runVerifyWith(s graph.Store, stdout, stderr io.Writer, files []string) int {
	docs, tests, err := s.Bindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	bindings := reviewBindings(docs, tests)
	codes := make([]string, 0, len(bindings))
	for code := range bindings {
		codes = append(codes, code)
	}
	slices.Sort(codes)

	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	loc, err := graph.NewLocator(idx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	depends, err := s.Depends()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	digests, err := computeDigests(files, loc, depends, bindings, codes)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	issues := make([]verifyIssue, 0)
	for _, code := range codes {
		rec, ok, err := readConfirmation(code)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if !ok {
			issues = append(issues, verifyIssue{Code: code, Reason: "missing confirmation"})
			continue
		}
		if rec.Digest != digests[code] {
			issues = append(issues, verifyIssue{Code: code, Reason: "digest changed"})
		}
	}

	if err := json.NewEncoder(stdout).Encode(verifyReport{Checked: len(codes), Issues: issues}); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	for _, i := range issues {
		fmt.Fprintf(stderr, "%s: %s; run freshfish confirm %s\n", i.Code, i.Reason, i.Code)
	}
	if len(issues) > 0 {
		return 1
	}
	return 0
}
