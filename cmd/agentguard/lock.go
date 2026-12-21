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
	"os/exec"
	"slices"
	"strings"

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

func gitHead(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "HEAD").Output()
	if err != nil {
		var failed *exec.ExitError
		if errors.As(err, &failed) {
			return "", fmt.Errorf("git rev-parse HEAD: %s", strings.TrimSpace(string(failed.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func runConfirmWith(s graph.Store, stdout, stderr io.Writer, files []string, commit string) int {
	bindings, err := s.DocBindings()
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
	entries := map[string]lockEntry{}
	for _, code := range codes {
		d, err := docStateDigest(files, idx, code, bindings[code])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		entries[code] = lockEntry{Commit: commit, Digest: d}
	}
	body, err := json.MarshalIndent(lockFile{Version: 1, Entries: entries}, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := os.WriteFile(docsLockPath, append(body, '\n'), 0o644); err != nil {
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
	bindings, err := s.DocBindings()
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
	issues := make([]lockIssue, 0)
	for _, code := range codes {
		e, ok := lock.Entries[code]
		if !ok {
			issues = append(issues, lockIssue{Code: code, Reason: "missing confirmation"})
			continue
		}
		d, err := docStateDigest(files, idx, code, bindings[code])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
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
	if l.Entries == nil {
		l.Entries = map[string]lockEntry{}
	}
	return l, nil
}

// docStateDigest hashes the code-covered files and the bound docs for one code node.
func docStateDigest(files []string, idx graph.Index, code string, docs []string) (string, error) {
	set := map[string]bool{}
	for _, f := range files {
		if f == docsLockPath {
			continue
		}
		if m, ok := idx.Locate(f); ok && m.Code == code {
			set[f] = true
		}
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
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", f, len(b))
		h.Write(b)
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
