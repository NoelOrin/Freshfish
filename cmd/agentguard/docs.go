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
// blocks (exit 1) until the review is confirmed via agentguard confirm.
func runDocs(ctx context.Context, s graph.Store, stdout, stderr io.Writer, base string) int {
	if base == "--staged" {
		return runDocsWith(ctx, s, stdout, stderr, "--staged", stagedChanged, confirmedByLock)
	}
	return runDocsWith(ctx, s, stdout, stderr, base, gitChanged, confirmedByLock)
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
	for _, code := range scope.codes() {
		docs := scope.DocBindings[code]
		if len(docs) == 0 {
			continue
		}
		nodes, err := docNodeReviews(s, scope.Index, docs)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		module, err := moduleReviewFor(s, scope.Index, scope.ByCode[code][0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		ok := state[code]
		reviews = append(reviews, docReview{
			Code:         code,
			ChangedFiles: scope.ByCode[code],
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
		fmt.Fprintln(stderr, "  复核后运行 agentguard confirm 通过门禁")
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

func confirmedByLock(ctx context.Context, s graph.Store, scope changeScope) (map[string]bool, error) {
	files, err := gitFiles(ctx)
	if err != nil {
		return nil, err
	}
	lock, err := readLock()
	if err != nil {
		return nil, err
	}
	digests, err := stateDigestFor(files, scope.Index, scope.DocBindings, scope.ByCode)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(digests))
	for code, d := range digests {
		e, ok := lock.Entries[code]
		out[code] = ok && e.Digest == d
	}
	return out, nil
}

func docNodeReviews(s graph.Store, idx graph.Index, docs []string) ([]docNodeReview, error) {
	set := map[string]bool{}
	for _, d := range docs {
		if m, ok := idx.Locate(d); ok {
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

func moduleReviewFor(s graph.Store, idx graph.Index, file string) (*moduleReview, error) {
	m, ok := idx.Locate(file)
	if !ok || m.Module == "" {
		return nil, nil
	}
	n, err := s.Node(m.Module)
	if err != nil {
		return nil, err
	}
	return &moduleReview{ID: m.Module, Summary: n.Summary, Duty: n.Duty, Boundary: n.Boundary}, nil
}
