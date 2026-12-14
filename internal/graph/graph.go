package graph

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

const IndexFile = "paths.json"
const maxItems = 32

type Store struct{ FS fs.FS }
type Node struct {
	Kind    string          `json:"kind"`
	Summary string          `json:"summary"`
	Refs    []string        `json:"refs,omitempty"`
	Paths   []string        `json:"paths,omitempty"`
	Command []string        `json:"command,omitempty"`
	Start   string          `json:"start,omitempty"`
	Steps   map[string]Step `json:"steps,omitempty"`
}
type Step struct {
	Business string `json:"business"`
	Pass     string `json:"pass"`
	Fail     string `json:"fail"`
}
type Match struct {
	Code     string   `json:"code"`
	Module   string   `json:"module"`
	Business []string `json:"business"`
}
type Index map[string]Match

func ID(s string) bool {
	if s == "" || len(s) > 80 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.') {
			return false
		}
	}
	return s != "." && s != ".."
}
func RepoPath(s string) bool {
	return s != "." && fs.ValidPath(s) && !strings.ContainsAny(s, "\\:\x00\r\n")
}
func read[T any](s Store, name string, limit int64) (T, error) {
	var out T
	info, err := fs.Stat(s.FS, name)
	if err != nil {
		return out, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return out, fmt.Errorf("%s: invalid file or size exceeds %d bytes", name, limit)
	}
	b, err := fs.ReadFile(s.FS, name)
	if err != nil {
		return out, err
	}
	if int64(len(b)) > limit {
		return out, fmt.Errorf("%s: exceeds size limit", name)
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if !json.Valid(b) {
		return out, fmt.Errorf("%s: invalid JSON", name)
	}
	if err = d.Decode(&out); err != nil {
		return out, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}
func (s Store) Node(id string) (Node, error) {
	if !ID(id) {
		return Node{}, fmt.Errorf("invalid node ID %q", id)
	}
	file := "nodes/" + id + ".json"
	n, e := read[Node](s, file, 16384)
	if e != nil {
		return n, e
	}
	invalid := func(msg string) (Node, error) { return n, fmt.Errorf("%s: %s", file, msg) }
	if strings.TrimSpace(n.Summary) == "" || len(n.Summary) > 512 {
		return invalid("add a nonempty summary (max 512 bytes)")
	}
	if len(n.Refs) > maxItems || len(n.Steps) > maxItems || len(n.Paths) > maxItems || len(n.Command) > maxItems {
		return invalid("too many entries")
	}
	for _, ref := range n.Refs {
		if !ID(ref) {
			return invalid("invalid reference " + ref)
		}
	}
	switch n.Kind {
	case "workflow":
		if len(n.Refs)+len(n.Paths)+len(n.Command) != 0 {
			return invalid("workflow only declares steps")
		}
		if e := n.validateFlow(); e != nil {
			return invalid(e.Error())
		}
	case "business", "module":
		if len(n.Refs) != 1 || len(n.Paths)+len(n.Command)+len(n.Steps) != 0 || n.Start != "" {
			return invalid("requires exactly one reference to the next layer")
		}
	case "code":
		if len(n.Paths) == 0 || len(n.Command) == 0 || strings.TrimSpace(n.Command[0]) == "" || len(n.Refs)+len(n.Steps) != 0 || n.Start != "" {
			return invalid("requires paths and a command")
		}
		for _, p := range n.Paths {
			if !RepoPath(strings.TrimSuffix(p, "/")) {
				return invalid("invalid path " + p)
			}
		}
	default:
		return invalid("unknown kind")
	}
	return n, nil
}
func (s Store) Events() (map[string]string, error) {
	return read[map[string]string](s, "events.json", 65536)
}
func (s Store) Index() (Index, error) { return read[Index](s, IndexFile, 8<<20) }
func (i Index) Locate(p string) (Match, bool) {
	if !RepoPath(p) {
		return Match{}, false
	}
	if m, ok := i[p]; ok {
		return m, true
	}
	for p != "." {
		if m, ok := i[p+"/"]; ok {
			return m, true
		}
		p = path.Dir(p)
	}
	return Match{}, false
}
func (s Store) Build() (Index, error) {
	entries, e := fs.ReadDir(s.FS, "nodes")
	if e != nil {
		return nil, e
	}
	nodes := map[string]Node{}
	ids := []string{}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(ent.Name(), ".json")
		n, e := s.Node(id)
		if e != nil {
			return nil, e
		}
		nodes[id] = n
		ids = append(ids, id)
	}
	events, e := s.Events()
	if e != nil {
		return nil, e
	}
	if len(events) == 0 {
		return nil, errors.New("events.json: no events")
	}
	for event, id := range events {
		if !ID(event) || nodes[id].Kind != "workflow" {
			return nil, fmt.Errorf("events.json: %q does not reference a workflow: %q", event, id)
		}
	}
	modules := map[string]string{}
	businesses := map[string][]string{}
	for _, id := range ids {
		n := nodes[id]
		switch n.Kind {
		case "workflow":
			for _, step := range n.Steps {
				if nodes[step.Business].Kind != "business" {
					return nil, fmt.Errorf("%s: expected business %q", id, step.Business)
				}
			}
		case "business":
			ref := n.Refs[0]
			if nodes[ref].Kind != "module" {
				return nil, fmt.Errorf("%s: expected module %q", id, ref)
			}
			businesses[ref] = append(businesses[ref], id)
		case "module":
			ref := n.Refs[0]
			if nodes[ref].Kind != "code" {
				return nil, fmt.Errorf("%s: expected code %q", id, ref)
			}
			if prior := modules[ref]; prior != "" {
				return nil, fmt.Errorf("%s: code %q already owned by %s", id, ref, prior)
			}
			modules[ref] = id
		}
	}
	output := Index{}
	claimed := map[string]string{}
	for _, id := range ids {
		n := nodes[id]
		if n.Kind != "code" {
			continue
		}
		mod := modules[id]
		if mod == "" {
			return nil, fmt.Errorf("%s: no owning module", id)
		}
		bs := businesses[mod]
		slices.Sort(bs)
		if len(bs) > maxItems {
			return nil, fmt.Errorf("%s: too many business references", mod)
		}
		for _, p := range n.Paths {
			key := strings.TrimSuffix(p, "/")
			if old, ok := claimed[key]; ok {
				return nil, fmt.Errorf("path %q claimed by %s and %s", key, old, id)
			}
			claimed[key] = id
			output[p] = Match{id, mod, bs}
		}
	}
	return output, nil
}
