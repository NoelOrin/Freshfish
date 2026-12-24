package graph

import (
	"io/fs"
	"strings"
)

// Bindings returns the documentation and test paths declared by each code node.
// Both maps are built in one walk of nodes/ so every node file is parsed once.
func (s Store) Bindings() (docs, tests map[string][]string, err error) {
	entries, err := fs.ReadDir(s.FS, "nodes")
	if err != nil {
		return nil, nil, err
	}
	docs, tests = map[string][]string{}, map[string][]string{}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(ent.Name(), ".json")
		n, err := s.Node(id)
		if err != nil {
			return nil, nil, err
		}
		if n.Kind != "code" {
			continue
		}
		if len(n.Docs) > 0 {
			docs[id] = n.Docs
		}
		if len(n.Tests) > 0 {
			tests[id] = n.Tests
		}
	}
	return docs, tests, nil
}

// DocBindings returns the documentation paths declared by each code node.
func (s Store) DocBindings() (map[string][]string, error) {
	docs, _, err := s.Bindings()
	return docs, err
}

// TestBindings returns the test paths declared by each code node.
func (s Store) TestBindings() (map[string][]string, error) {
	_, tests, err := s.Bindings()
	return tests, err
}
