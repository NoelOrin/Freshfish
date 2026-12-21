package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"agentguard/internal/graph"
)

type staleEntry struct {
	Code        string   `json:"code"`
	Docs        []string `json:"docs"`
	CodeChanged int64    `json:"codeChanged"`
	DocsChanged int64    `json:"docsChanged"`
}

type staleReport struct {
	Stale []staleEntry `json:"stale"`
}

type lastChangeFunc func(context.Context, []string) (int64, error)

// runStale reports docs whose bound code changed after the docs last changed.
// It is a report: findings still exit 0 and never block.
func runStale(ctx context.Context, s graph.Store, stdout, stderr io.Writer) int {
	return runStaleWith(ctx, s, stdout, stderr, gitLastChange)
}

func gitLastChange(ctx context.Context, paths []string) (int64, error) {
	args := append([]string{"log", "-1", "--format=%ct", "--"}, paths...)
	out, err := exec.CommandContext(ctx, "git", args...).Output()
	if err != nil {
		var failed *exec.ExitError
		if errors.As(err, &failed) {
			return 0, fmt.Errorf("git log: %s", strings.TrimSpace(string(failed.Stderr)))
		}
		return 0, err
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return 0, nil
	}
	return strconv.ParseInt(v, 10, 64)
}

func runStaleWith(ctx context.Context, s graph.Store, stdout, stderr io.Writer, last lastChangeFunc) int {
	bindings, err := s.DocBindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	codes := make([]string, 0, len(bindings))
	for code := range bindings {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	stale := make([]staleEntry, 0)
	for _, code := range codes {
		n, err := s.Node(code)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		codeAt, err := last(ctx, n.Paths)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		docsAt, err := last(ctx, bindings[code])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if codeAt > docsAt {
			stale = append(stale, staleEntry{Code: code, Docs: bindings[code], CodeChanged: codeAt, DocsChanged: docsAt})
		}
	}
	if err := json.NewEncoder(stdout).Encode(staleReport{Stale: stale}); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	for _, e := range stale {
		fmt.Fprintf(stderr, "%s: code changed after its docs; review %s\n", e.Code, strings.Join(e.Docs, ", "))
	}
	return 0
}
