package graph

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// RunSpec is the resolved execution request for one workflow step.
type RunSpec struct {
	Step    string
	Argv    []string
	Dir     string
	Timeout time.Duration
}

func (n Node) validateFlow() error {
	visiting := map[string]bool{}
	seen := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if id == "passed" || id == "blocked" {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("cycle at %q", id)
		}
		if seen[id] {
			return nil
		}
		s, ok := n.Steps[id]
		if !ok || !ID(id) || !ID(s.Business) {
			return fmt.Errorf("invalid step %q", id)
		}
		visiting[id] = true
		for _, next := range []string{s.Pass, s.Fail} {
			if e := visit(next); e != nil {
				return e
			}
		}
		delete(visiting, id)
		seen[id] = true
		return nil
	}
	if len(n.Steps) == 0 {
		return fmt.Errorf("no workflow steps")
	}
	if e := visit(n.Start); e != nil {
		return e
	}
	if len(seen) != len(n.Steps) {
		return fmt.Errorf("unreachable workflow steps")
	}
	return nil
}

func (s Store) workflow(event string) (Node, error) {
	if !ID(event) {
		return Node{}, fmt.Errorf("invalid event %q", event)
	}
	events, e := s.Events()
	if e != nil {
		return Node{}, e
	}
	id, ok := events[event]
	if !ok {
		return Node{}, fmt.Errorf("unknown event %q", event)
	}
	return s.typed(id, "workflow")
}
func (s Store) typed(id, kind string) (Node, error) {
	n, e := s.Node(id)
	if e == nil && n.Kind != kind {
		e = fmt.Errorf("%s: expected %s, got %s", id, kind, n.Kind)
	}
	return n, e
}

// Trigger resolves only businesses reached by the selected workflow. Each
// step executes the code explicitly selected by step.Code; pass/fail branch
// semantics are unchanged.
func (s Store) Trigger(ctx context.Context, event string, run func(context.Context, RunSpec) (bool, error)) (string, error) {
	n, e := s.workflow(event)
	if e != nil {
		return "", e
	}
	// Resolve and validate each node once per run; steps may revisit the same chain.
	cache := map[string]Node{}
	resolve := func(id, kind string) (Node, error) {
		if node, ok := cache[id]; ok {
			if node.Kind != kind {
				return Node{}, fmt.Errorf("%s: expected %s, got %s", id, kind, node.Kind)
			}
			return node, nil
		}
		node, err := s.typed(id, kind)
		if err != nil {
			return Node{}, err
		}
		cache[id] = node
		return node, nil
	}
	id := n.Start
	for id != "passed" && id != "blocked" {
		if e := ctx.Err(); e != nil {
			return "", e
		}
		step := n.Steps[id]
		b, e := resolve(step.Business, "business")
		if e != nil {
			return "", e
		}
		if _, e := resolve(b.Refs[0], "module"); e != nil {
			return "", e
		}
		c, e := resolve(step.Code, "code")
		if e != nil {
			return "", e
		}
		var timeout time.Duration
		if c.Timeout != "" {
			d, err := time.ParseDuration(c.Timeout)
			if err != nil {
				return "", fmt.Errorf("step %s: invalid timeout %q: %w", id, c.Timeout, err)
			}
			timeout = d
		}
		ok, e := run(ctx, RunSpec{Step: id, Argv: c.Command, Dir: c.Dir, Timeout: timeout})
		if e != nil {
			return "", fmt.Errorf("step %s: %w", id, e)
		}
		id = step.Fail
		if ok {
			id = step.Pass
		}
	}
	return id, nil
}

// Mermaid renders one orchestration, without expanding any referenced businesses.
func (s Store) Mermaid(event string) (string, error) {
	n, e := s.workflow(event)
	if e != nil {
		return "", e
	}
	ids := slices.Sorted(maps.Keys(n.Steps))
	names := map[string]string{"passed": "passed", "blocked": "blocked"}
	for i, id := range ids {
		names[id] = fmt.Sprintf("step%d", i)
	}
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	fmt.Fprintf(&b, "  event[\"%s\"] --> %s\n", event, names[n.Start])
	for _, id := range ids {
		step := n.Steps[id]
		name := names[id]
		fmt.Fprintf(&b, "  %s[\"%s: %s\"] -->|pass| %s\n  %s -->|fail| %s\n", name, id, step.Business, names[step.Pass], name, names[step.Fail])
	}
	return b.String(), nil
}
