package main

import (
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

	"agentguard/internal/graph"
)

const docsLockPath = ".agentguard/docs.lock.json"

type lockEntry struct {
	Commit string `json:"commit"`
	Digest string `json:"digest"`
}

type lockFile struct {
	Version int                  `json:"version"`
	Entries map[string]lockEntry `json:"entries"`
}

type lockIssue struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

type lockReport struct {
	Checked int         `json:"checked"`
	Issues  []lockIssue `json:"issues"`
}

type confirmReport struct {
	Confirmed []string `json:"confirmed"`
}

// runConfirm records the current code and docs state as a confirmation.
func runConfirm(ctx context.Context, s graph.Store, stdout, stderr io.Writer) int {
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
	return runConfirmWith(s, stdout, stderr, files, head)
}

func runConfirmWith(s graph.Store, stdout, stderr io.Writer, files []string, commit string) int {
	bindings, _, err := s.Bindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	codes := make([]string, 0, len(bindings))
	for code := range bindings {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	digests, err := stateDigests(files, idx, bindings)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	entries := make(map[string]lockEntry, len(codes))
	for _, code := range codes {
		entries[code] = lockEntry{Commit: commit, Digest: digests[code]}
	}
	body, err := json.MarshalIndent(lockFile{Version: 1, Entries: entries}, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := writeAtomic(docsLockPath, append(body, '\n'), 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := json.NewEncoder(stdout).Encode(confirmReport{Confirmed: codes}); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return 0
}

// runLock checks that the committed confirmation still matches the worktree.
func runLock(ctx context.Context, s graph.Store, stdout, stderr io.Writer) int {
	files, err := gitFiles(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return runLockWith(s, stdout, stderr, files)
}

func runLockWith(s graph.Store, stdout, stderr io.Writer, files []string) int {
	lock, err := readLock()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	bindings, _, err := s.Bindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	codes := make([]string, 0, len(bindings))
	for code := range bindings {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	digests, err := stateDigests(files, idx, bindings)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	issues := make([]lockIssue, 0)
	for _, code := range codes {
		e, ok := lock.Entries[code]
		if !ok {
			issues = append(issues, lockIssue{Code: code, Reason: "missing confirmation"})
			continue
		}
		d := digests[code]
		if e.Digest != d {
			issues = append(issues, lockIssue{Code: code, Reason: "digest changed"})
		}
	}
	if err := json.NewEncoder(stdout).Encode(lockReport{Checked: len(codes), Issues: issues}); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	for _, i := range issues {
		fmt.Fprintf(stderr, "%s: %s; run agentguard confirm\n", i.Code, i.Reason)
	}
	if len(issues) > 0 {
		return 1
	}
	return 0
}

func readLock() (lockFile, error) {
	l := lockFile{Entries: map[string]lockEntry{}}
	b, err := os.ReadFile(docsLockPath)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return l, fmt.Errorf("%s: %w", docsLockPath, err)
	}
	if l.Version != 1 {
		return l, fmt.Errorf("%s: unsupported version %d", docsLockPath, l.Version)
	}
	if l.Entries == nil {
		l.Entries = map[string]lockEntry{}
	}
	return l, nil
}

// writeAtomic writes via a same-directory temp file and rename so readers never
// observe a truncated lock file.
func writeAtomic(name string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(name)
	f, err := os.CreateTemp(dir, ".lock-*")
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

// stateDigests hashes each code node's covered files and bound docs in a single
// pass: files are grouped by owner once, then each digest is computed from its
// own group plus bound docs.
func stateDigests(files []string, idx graph.Index, bindings map[string][]string) (map[string]string, error) {
	return stateDigestFor(files, idx, bindings, nil)
}

func stateDigestFor(files []string, idx graph.Index, bindings map[string][]string, only map[string][]string) (map[string]string, error) {
	owned := map[string][]string{}
	for _, f := range files {
		if f == docsLockPath {
			continue
		}
		if m, ok := idx.Locate(f); ok {
			owned[m.Code] = append(owned[m.Code], f)
		}
	}
	out := make(map[string]string, len(bindings))
	for code, docs := range bindings {
		if only != nil {
			if _, ok := only[code]; !ok {
				continue
			}
		}
		set := map[string]bool{}
		for _, f := range owned[code] {
			set[f] = true
		}
		for _, d := range docs {
			set[d] = true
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
		out[code] = "sha256:" + hex.EncodeToString(h.Sum(nil))
	}
	return out, nil
}
