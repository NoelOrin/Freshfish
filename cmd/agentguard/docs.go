package main

import (
	"bytes"
	"context"
	"encoding/json"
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

func runDocs(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string) int {
	if base == "" || strings.HasPrefix(base, "-") {
		fmt.Fprintln(stderr, "invalid base")
		return 2
	}
	changed := map[string]bool{}
	for _, argv := range [][]string{
		{"git", "-c", "core.quotePath=false", "diff", "--name-only", "-z", base},
		{"git", "ls-files", "--others", "--exclude-standard", "-z"},
	} {
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		for _, p := range strings.Split(out.String(), "\x00") {
			if p != "" {
				changed[p] = true
			}
		}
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
	violations := []docViolation{}
	seen := map[string]bool{}
	for p := range changed {
		if docPaths[p] {
			continue
		}
		m, ok := idx.Locate(p)
		if !ok || seen[m.Code] {
			continue
		}
		docs := bindings[m.Code]
		if len(docs) == 0 {
			continue
		}
		synced := false
		for _, d := range docs {
			if changed[d] {
				synced = true
				break
			}
		}
		if !synced {
			violations = append(violations, docViolation{Code: m.Code, Docs: docs})
			seen[m.Code] = true
		}
	}
	slices.SortFunc(violations, func(a, b docViolation) int { return strings.Compare(a.Code, b.Code) })
	report := docReport{Base: base, Changed: len(changed), Violations: violations}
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
