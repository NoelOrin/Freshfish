package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"agentguard/internal/graph"
)

// changedFunc lists repository-relative paths changed since base.
type changedFunc func(context.Context, string) ([]string, error)

// changeScope is the single classification of a change set shared by docs and tests.
type changeScope struct {
	Base         string
	Changed      int
	ChangedSet   map[string]bool
	Index        graph.Index
	DocBindings  map[string][]string
	TestBindings map[string][]string
	ByCode       map[string][]string
}

func loadChangeScope(ctx context.Context, s graph.Store, stderr io.Writer, base string, changed changedFunc) (changeScope, int) {
	if base == "" || (strings.HasPrefix(base, "-") && base != "--staged") {
		fmt.Fprintln(stderr, "invalid base")
		return changeScope{}, 2
	}
	paths, err := changed(ctx, base)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}
	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}
	docBindings, testBindings, err := s.Bindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return changeScope{}, 2
	}
	nonSource := map[string]bool{}
	for _, table := range []map[string][]string{docBindings, testBindings} {
		for _, ps := range table {
			for _, p := range ps {
				nonSource[p] = true
			}
		}
	}
	changedSet := map[string]bool{}
	for _, p := range paths {
		if p != "" {
			changedSet[p] = true
		}
	}
	byCode := map[string][]string{}
	for p := range changedSet {
		if nonSource[p] || strings.HasSuffix(p, "_test.go") {
			continue
		}
		if m, ok := idx.Locate(p); ok {
			byCode[m.Code] = append(byCode[m.Code], p)
		}
	}
	for code := range byCode {
		slices.Sort(byCode[code])
	}
	return changeScope{
		Base:         base,
		Changed:      len(changedSet),
		ChangedSet:   changedSet,
		Index:        idx,
		DocBindings:  docBindings,
		TestBindings: testBindings,
		ByCode:       byCode,
	}, 0
}

func (c changeScope) codes() []string {
	codes := make([]string, 0, len(c.ByCode))
	for code := range c.ByCode {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return codes
}
