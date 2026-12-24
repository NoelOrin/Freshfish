package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"agentguard/internal/graph"
)

type testViolation struct {
	Code  string   `json:"code"`
	Tests []string `json:"tests"`
}

type testReport struct {
	Base       string          `json:"base"`
	Changed    int             `json:"changed"`
	Violations []testViolation `json:"violations"`
}

// runTests is the test sync gate: code changed, bound test files must change too.
func runTests(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string) int {
	if base == "--staged" {
		return runTestsWith(ctx, s, stdout, stderr, "--staged", stagedChanged)
	}
	return runTestsWith(ctx, s, stdout, stderr, base, gitChanged)
}

func runTestsWith(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string, changed changedFunc) int {
	scope, code := loadChangeScope(ctx, s, stderr, base, changed)
	if code != 0 {
		return code
	}
	violations := []testViolation{}
	for _, code := range scope.codes() {
		tests := scope.TestBindings[code]
		if len(tests) == 0 || slices.ContainsFunc(tests, func(t string) bool { return scope.ChangedSet[t] }) {
			continue
		}
		violations = append(violations, testViolation{Code: code, Tests: tests})
	}
	report := testReport{Base: scope.Base, Changed: scope.Changed, Violations: violations}
	if err := json.NewEncoder(stdout).Encode(report); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	for _, v := range violations {
		fmt.Fprintf(stderr, "%s: change one of %s\n", v.Code, strings.Join(v.Tests, ", "))
	}
	if len(violations) > 0 {
		return 1
	}
	return 0
}
