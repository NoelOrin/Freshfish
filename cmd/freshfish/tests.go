package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"freshfish/internal/graph"
)

type testReview struct {
	Code         string        `json:"code"`
	ChangedFiles []string      `json:"changedFiles"`
	ChangedTests []string      `json:"changedTests"`
	ImpactedBy   []string      `json:"impactedBy,omitempty"`
	Tests        []string      `json:"tests"`
	Module       *moduleReview `json:"module,omitempty"`
	Confirmed    bool          `json:"confirmed"`
}

type testReviewReport struct {
	Base    string       `json:"base"`
	Changed int          `json:"changed"`
	Reviews []testReview `json:"reviews"`
}

// runTests reminds the agent to review bound tests when their code changes and
// blocks (exit 1) until the review is confirmed via freshfish confirm. It never
// requires the test files themselves to change.
func runTests(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string) int {
	if base == "--staged" {
		return runTestsWith(ctx, s, stdout, stderr, "--staged", stagedChanged, confirmedByRecords)
	}
	return runTestsWith(ctx, s, stdout, stderr, base, gitChanged, confirmedByRecords)
}

func runTestsWith(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string, changed changedFunc, confirmed confirmFunc) int {
	scope, code := loadChangeScope(ctx, s, stderr, base, changed)
	if code != 0 {
		return code
	}
	state, err := confirmed(ctx, s, scope)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	reviews := make([]testReview, 0)
	blocked := false
	for _, code := range sortedMapKeys(scope.TestBindings) {
		tests := scope.TestBindings[code]
		changedFiles := orEmpty(scope.ChangedFiles[code])
		changedTests := orEmpty(scope.ChangedTests[code])
		impactedBy := scope.ImpactedBy[code]
		if len(tests) == 0 ||
			(len(changedFiles) == 0 && len(changedTests) == 0 && len(impactedBy) == 0) {
			continue
		}
		module, err := moduleReviewFor(s, scope.Modules, code)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		ok := state[code]
		reviews = append(reviews, testReview{
			Code:         code,
			ChangedFiles: changedFiles,
			ChangedTests: changedTests,
			ImpactedBy:   impactedBy,
			Tests:        tests,
			Module:       module,
			Confirmed:    ok,
		})
		if ok {
			continue
		}
		blocked = true
		fmt.Fprintf(stderr, "%s: 代码已变更，请复核对应测试是否需要更新: %s\n", code, strings.Join(tests, ", "))
		if module != nil {
			fmt.Fprintf(stderr, "  module %s: duty=%s; boundary=%s\n", module.ID, module.Duty, module.Boundary)
		}
		fmt.Fprintln(stderr, "  复核后运行 freshfish confirm 通过门禁")
	}
	if err := json.NewEncoder(stdout).Encode(testReviewReport{Base: scope.Base, Changed: scope.Changed, Reviews: reviews}); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if blocked {
		return 1
	}
	return 0
}
