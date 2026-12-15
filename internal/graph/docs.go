package graph

import (
	"io/fs"
	"strings"
)

// DocBindings returns the documentation paths declared by each code node.
func (s Store) DocBindings() (map[string][]string, error) {
	entries, err := fs.ReadDir(s.FS, "nodes")
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(ent.Name(), ".json")
		n, err := s.Node(id)
		if err != nil {
			return nil, err
		}
		if n.Kind == "code" && len(n.Docs) > 0 {
			out[id] = n.Docs
		}
	}
	return out, nil
}
