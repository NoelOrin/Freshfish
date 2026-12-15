package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"

	"agentguard/internal/graph"
)

type docViolation struct {
	Code string   `json:"code"`
	Docs []string `json:"docs"`
}

type docReport struct {
	Base       string         `json:"base"`
	Changed    int            `json:"changed"`
	Violations []docViolation `json:"violations"`
}

// changedFunc lists repository-relative paths changed since base.
type changedFunc func(context.Context, string) ([]string, error)

func runDocs(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string) int {
	return runDocsWith(ctx, s, stdout, stderr, base, gitChanged)
}

// runDocsWith decides the gate from a change set; only gitChanged touches git.
func runDocsWith(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string, changed changedFunc) int {
	if base == "" || strings.HasPrefix(base, "-") {
		fmt.Fprintln(stderr, "invalid base")
		return 2
	}
	paths, err := changed(ctx, base)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	bindings, err := s.DocBindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	docPaths := map[string]bool{}
	for _, docs := range bindings {
		for _, d := range docs {
			docPaths[d] = true
		}
	}
	changedSet := map[string]bool{}
	for _, p := range paths {
		if p != "" {
			changedSet[p] = true
		}
	}
	violations := []docViolation{}
	seen := map[string]bool{}
	for p := range changedSet {
		if docPaths[p] {
			continue
		}
		m, ok := idx.Locate(p)
		if !ok || seen[m.Code] {
			continue
		}
		docs := bindings[m.Code]
		if len(docs) == 0 || slices.ContainsFunc(docs, func(d string) bool { return changedSet[d] }) {
			continue
		}
		violations = append(violations, docViolation{Code: m.Code, Docs: docs})
		seen[m.Code] = true
	}
	slices.SortFunc(violations, func(a, b docViolation) int { return strings.Compare(a.Code, b.Code) })
	report := docReport{Base: base, Changed: len(changedSet), Violations: violations}
	if err := json.NewEncoder(stdout).Encode(report); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	for _, v := range violations {
		fmt.Fprintf(stderr, "%s: change one of %s\n", v.Code, strings.Join(v.Docs, ", "))
	}
	if len(violations) > 0 {
		return 1
	}
	return 0
}

// gitChanged reads working tree changes against base plus untracked files.
func gitChanged(ctx context.Context, base string) ([]string, error) {
	var paths []string
	for _, argv := range [][]string{
		{"git", "-c", "core.quotePath=false", "diff", "--name-only", "-z", base},
		{"git", "ls-files", "--others", "--exclude-standard", "-z"},
	} {
		out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
		if err != nil {
			var failed *exec.ExitError
			if errors.As(err, &failed) {
				return nil, fmt.Errorf("%s: %s", strings.Join(argv, " "), strings.TrimSpace(string(failed.Stderr)))
			}
			return nil, err
		}
		for _, p := range strings.Split(string(out), "\x00") {
			if p != "" {
				paths = append(paths, p)
			}
		}
	}
	return paths, nil
}
