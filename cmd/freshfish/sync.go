package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"freshfish/internal/graph"
)

// changedFunc lists repository-relative paths changed since base.
type changedFunc func(context.Context, string) ([]string, error)

// changeScope is the single classification of a change set shared by docs
// and tests. ChangedFiles/ChangedDocs/ChangedTests map a code to the changed
// paths classified into that bucket; ImpactedBy maps a downstream code to
// the direct-source seeds whose changes propagate to it.
type changeScope struct {
	Base         string
	Changed      int
	ChangedSet   map[string]bool
	Locate       *graph.Locator
	DocBindings  map[string][]string
	TestBindings map[string][]string
	Depends      map[string][]string
	Modules      map[string]string
	ChangedFiles map[string][]string
	ChangedDocs  map[string][]string
	ChangedTests map[string][]string
	ImpactedBy   map[string][]string
}

func loadChangeScope(ctx context.Context, s graph.Store, stderr io.Writer, base string, changed changedFunc) (changeScope, int) {
	actualBase := base
	if base == "--auto" {
		resolved, err := resolveBase(ctx, s, base)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return changeScope{}, 2
		}
		actualBase = resolved
	} else if base == "" || (strings.HasPrefix(base, "-") && base != "--staged") {
		fmt.Fprintln(stderr, "invalid base")
		return changeScope{}, 2
	}

	paths, err := changed(ctx, actualBase)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}
	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}
	loc, err := graph.NewLocator(idx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}
	docBindings, testBindings, err := s.Bindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}
	depends, err := s.Depends()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}
	modules, err := s.CodeModules()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}

	changedSet := map[string]bool{}
	for _, p := range paths {
		if p != "" {
			changedSet[p] = true
		}
	}
	changedFiles, changedDocs, changedTests := classifyChanges(changedSet, loc, docBindings, testBindings)
	impactedBy := computeImpactedBy(changedFiles, depends)

	return changeScope{
		Base:         actualBase,
		Changed:      len(changedSet),
		ChangedSet:   changedSet,
		Locate:       loc,
		DocBindings:  docBindings,
		TestBindings: testBindings,
		Depends:      depends,
		Modules:      modules,
		ChangedFiles: changedFiles,
		ChangedDocs:  changedDocs,
		ChangedTests: changedTests,
		ImpactedBy:   impactedBy,
	}, 0
}

// classifyChanges applies the per-file priority: a path bound as a doc is
// changedDocs for every code binding it; otherwise a bound test is
// changedTests; otherwise a located path is a direct source change. A doc
// binding wins even when the same path is also bound as a test or owned.
func classifyChanges(changedSet map[string]bool, loc *graph.Locator, docBindings, testBindings map[string][]string) (files, docs, tests map[string][]string) {
	docOwners := map[string][]string{}
	for code, paths := range docBindings {
		for _, p := range paths {
			docOwners[p] = append(docOwners[p], code)
		}
	}
	testOwners := map[string][]string{}
	for code, paths := range testBindings {
		for _, p := range paths {
			testOwners[p] = append(testOwners[p], code)
		}
	}

	files = map[string][]string{}
	docs = map[string][]string{}
	tests = map[string][]string{}

	paths := make([]string, 0, len(changedSet))
	for p := range changedSet {
		paths = append(paths, p)
	}
	slices.Sort(paths)

	for _, p := range paths {
		if codes, ok := docOwners[p]; ok {
			for _, code := range codes {
				docs[code] = append(docs[code], p)
			}
			continue
		}
		if codes, ok := testOwners[p]; ok {
			for _, code := range codes {
				tests[code] = append(tests[code], p)
			}
			continue
		}
		if m, ok := loc.Locate(p); ok {
			files[m.Code] = append(files[m.Code], p)
		}
	}
	for code := range docs {
		slices.Sort(docs[code])
	}
	for code := range tests {
		slices.Sort(tests[code])
	}
	for code := range files {
		slices.Sort(files[code])
	}
	return files, docs, tests
}

// computeImpactedBy propagates direct source changes (ChangedFiles) along
// reverse dependency edges. If B dependsOn A, a change in A impacts B. Each
// seed BFS marks reachable codes; a seed is never appended to its own
// impactedBy, so dependency cycles terminate without self-listing. Only
// ChangedFiles seeds propagate; doc/test changes do not.
func computeImpactedBy(changedFiles map[string][]string, depends map[string][]string) map[string][]string {
	seeds := make([]string, 0, len(changedFiles))
	for code, paths := range changedFiles {
		if len(paths) > 0 {
			seeds = append(seeds, code)
		}
	}
	slices.Sort(seeds)

	reverse := map[string][]string{}
	for dependent, deps := range depends {
		for _, dep := range deps {
			reverse[dep] = append(reverse[dep], dependent)
		}
	}

	impacted := map[string][]string{}
	for _, seed := range seeds {
		visited := map[string]bool{seed: true}
		queue := []string{seed}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, next := range reverse[cur] {
				if !visited[next] {
					visited[next] = true
					queue = append(queue, next)
				}
			}
		}
		for code := range visited {
			if code == seed {
				continue
			}
			impacted[code] = append(impacted[code], seed)
		}
	}
	for code := range impacted {
		slices.Sort(impacted[code])
		impacted[code] = slices.Compact(impacted[code])
	}
	return impacted
}

// resolveBase resolves the --auto baseline. Explicit bases pass through.
// Precedence is FRESHFISH_BASE (blank/whitespace counts as unset), then the
// current branch upstream, then config.baseRef. A config decode error is
// returned when the config fallback is reached so a broken config exits 2.
func resolveBase(ctx context.Context, s graph.Store, base string) (string, error) {
	if base != "--auto" {
		return base, nil
	}
	if v := strings.TrimSpace(os.Getenv("FRESHFISH_BASE")); v != "" {
		return v, nil
	}
	if upstream, ok := gitUpstream(ctx); ok {
		if v := strings.TrimSpace(upstream); v != "" {
			return v, nil
		}
	}
	cfg, err := s.Config()
	if err != nil {
		return "", err
	}
	if v := strings.TrimSpace(cfg.BaseRef); v != "" {
		return v, nil
	}
	return "", errors.New("no base: set FRESHFISH_BASE, configure the branch upstream, or set config.baseRef")
}

// sortedMapKeys returns the sorted keys of a string-slice map.
func sortedMapKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// orEmpty returns a non-nil slice so JSON reports [] rather than null.
func orEmpty(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// reviewBindings unions doc and test bindings per code node: one confirmation
// record covers both the docs review and the tests review.
func reviewBindings(docs, tests map[string][]string) map[string][]string {
	out := make(map[string][]string, len(docs)+len(tests))
	for code, paths := range docs {
		out[code] = append(append([]string(nil), paths...), tests[code]...)
	}
	for code, paths := range tests {
		if _, ok := out[code]; ok {
			continue
		}
		out[code] = append([]string(nil), paths...)
	}
	return out
}
