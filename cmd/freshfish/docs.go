package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"freshfish/internal/graph"
)

type docNodeReview struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Owner   string `json:"owner"`
	Review  string `json:"review"`
}

type moduleReview struct {
	ID       string `json:"id"`
	Summary  string `json:"summary"`
	Duty     string `json:"duty"`
	Boundary string `json:"boundary"`
}

type docReview struct {
	Code         string          `json:"code"`
	ChangedFiles []string        `json:"changedFiles"`
	ChangedDocs  []string        `json:"changedDocs"`
	ImpactedBy   []string        `json:"impactedBy,omitempty"`
	Docs         []string        `json:"docs"`
	DocNodes     []docNodeReview `json:"docNodes"`
	Module       *moduleReview   `json:"module,omitempty"`
	Confirmed    bool            `json:"confirmed"`
}

type docReviewReport struct {
	Base    string      `json:"base"`
	Changed int         `json:"changed"`
	Reviews []docReview `json:"reviews"`
}

// confirmFunc reports which code nodes have a confirmation matching current state.
type confirmFunc func(context.Context, graph.Store, changeScope) (map[string]bool, error)

// runDocs reminds the agent to review bound docs when their code changes and
// blocks (exit 1) until the review is confirmed via freshfish confirm.
func runDocs(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string) int {
	if base == "--staged" {
		return runDocsWith(ctx, s, stdout, stderr, "--staged", stagedChanged, confirmedByRecords)
	}
	return runDocsWith(ctx, s, stdout, stderr, base, gitChanged, confirmedByRecords)
}

func runDocsWith(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string, changed changedFunc, confirmed confirmFunc) int {
	scope, code := loadChangeScope(ctx, s, stderr, base, changed)
	if code != 0 {
		return code
	}
	state, err := confirmed(ctx, s, scope)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	reviews := make([]docReview, 0)
	blocked := false
	for _, code := range sortedMapKeys(scope.DocBindings) {
		docs := scope.DocBindings[code]
		changedFiles := orEmpty(scope.ChangedFiles[code])
		changedDocs := orEmpty(scope.ChangedDocs[code])
		impactedBy := scope.ImpactedBy[code]
		if len(docs) == 0 ||
			(len(changedFiles) == 0 && len(changedDocs) == 0 && len(impactedBy) == 0) {
			continue
		}
		nodes, err := docNodeReviews(s, scope.Locate, docs)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		module, err := moduleReviewFor(s, scope.Modules, code)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		ok := state[code]
		reviews = append(reviews, docReview{
			Code:         code,
			ChangedFiles: changedFiles,
			ChangedDocs:  changedDocs,
			ImpactedBy:   impactedBy,
			Docs:         docs,
			DocNodes:     nodes,
			Module:       module,
			Confirmed:    ok,
		})
		if ok {
			continue
		}
		blocked = true
		fmt.Fprintf(stderr, "%s: 代码已变更，请复核对应文档是否需要更新: %s\n", code, strings.Join(docs, ", "))
		for _, n := range nodes {
			fmt.Fprintf(stderr, "  doc %s: owner=%s; review=%s\n", n.ID, n.Owner, n.Review)
		}
		if module != nil {
			fmt.Fprintf(stderr, "  module %s: duty=%s; boundary=%s\n", module.ID, module.Duty, module.Boundary)
		}
		fmt.Fprintln(stderr, "  复核后运行 freshfish confirm 通过门禁")
	}
	if err := json.NewEncoder(stdout).Encode(docReviewReport{Base: scope.Base, Changed: scope.Changed, Reviews: reviews}); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if blocked {
		return 1
	}
	return 0
}

func docNodeReviews(s graph.Store, loc *graph.Locator, docs []string) ([]docNodeReview, error) {
	set := map[string]bool{}
	for _, d := range docs {
		if m, ok := loc.Locate(d); ok {
			for _, id := range m.Docs {
				set[id] = true
			}
		}
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]docNodeReview, 0, len(ids))
	for _, id := range ids {
		n, err := s.Node(id)
		if err != nil {
			return nil, err
		}
		out = append(out, docNodeReview{ID: id, Summary: n.Summary, Owner: n.Owner, Review: n.Review})
	}
	return out, nil
}

// moduleReviewFor resolves the module owning code via the code→module map
// built from module refs. It no longer depends on a changed file's location.
func moduleReviewFor(s graph.Store, modules map[string]string, code string) (*moduleReview, error) {
	moduleID := modules[code]
	if moduleID == "" {
		return nil, nil
	}
	n, err := s.Node(moduleID)
	if err != nil {
		return nil, err
	}
	return &moduleReview{ID: moduleID, Summary: n.Summary, Duty: n.Duty, Boundary: n.Boundary}, nil
}
