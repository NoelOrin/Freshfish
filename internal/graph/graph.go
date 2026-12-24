package graph

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
)

const IndexFile = "paths.json"

const (
	maxItems     = 32
	maxSummary   = 512
	maxKnowledge = 512
	maxBody      = 4096
	maxTool      = 128
)

// Store reads node files concurrently during Build, so FS must be safe for concurrent use.
type Store struct{ FS fs.FS }
type Node struct {
	Kind     string          `json:"kind"`
	Summary  string          `json:"summary"`
	Trigger  string          `json:"trigger,omitempty"`
	Gate     string          `json:"gate,omitempty"`
	Goal     string          `json:"goal,omitempty"`
	Accept   string          `json:"accept,omitempty"`
	Duty     string          `json:"duty,omitempty"`
	Boundary string          `json:"boundary,omitempty"`
	Entry    string          `json:"entry,omitempty"`
	Verify   string          `json:"verify,omitempty"`
	Owner    string          `json:"owner,omitempty"`
	Review   string          `json:"review,omitempty"`
	Body     string          `json:"body,omitempty"`
	Tools    []string        `json:"tools,omitempty"`
	Docs     []string        `json:"docs,omitempty"`
	Tests    []string        `json:"tests,omitempty"`
	Refs     []string        `json:"refs,omitempty"`
	Paths    []string        `json:"paths,omitempty"`
	Command  []string        `json:"command,omitempty"`
	Start    string          `json:"start,omitempty"`
	Steps    map[string]Step `json:"steps,omitempty"`
}

type Step struct {
	Business string `json:"business"`
	Pass     string `json:"pass"`
	Fail     string `json:"fail"`
}

// layers names the knowledge each kind must carry, in validation order.
var layers = []struct {
	kind   string
	fields []string
}{
	{"workflow", []string{"trigger", "gate"}},
	{"business", []string{"goal", "accept"}},
	{"module", []string{"duty", "boundary"}},
	{"code", []string{"entry", "verify"}},
	{"doc", []string{"owner", "review"}},
}

type Match struct {
	Code     string   `json:"code"`
	Module   string   `json:"module"`
	Business []string `json:"business,omitempty"`
	Docs     []string `json:"docs,omitempty"`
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
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&out); err != nil {
		return out, fmt.Errorf("%s: %w", name, err)
	}
	if rest := bytes.TrimSpace(b[d.InputOffset():]); len(rest) > 0 {
		return out, fmt.Errorf("%s: trailing data", name)
	}
	return out, nil
}
func (s Store) Node(id string) (Node, error) {
	if !ID(id) {
		return Node{}, fmt.Errorf("invalid node ID %q", id)
	}
	file := "nodes/" + id + ".json"
	n, e := read[Node](s, file, 16384)
	if e == nil {
		if e = n.validate(); e != nil {
			e, n = fmt.Errorf("%s: %w", file, e), Node{}
		}
	}
	return n, e
}

// validate checks one node definition on its own; cross-node references belong to Build.
func (n Node) validate() error {
	if strings.TrimSpace(n.Summary) == "" || len(n.Summary) > maxSummary {
		return fmt.Errorf("add a nonempty summary (max %d bytes)", maxSummary)
	}
	if len(n.Refs) > maxItems || len(n.Steps) > maxItems || len(n.Paths) > maxItems || len(n.Command) > maxItems || len(n.Docs) > maxItems || len(n.Tests) > maxItems {
		return errors.New("too many entries")
	}
	for _, ref := range n.Refs {
		if !ID(ref) {
			return errors.New("invalid reference " + ref)
		}
	}
	if len(n.Docs) != 0 && n.Kind != "code" {
		return errors.New("docs belong to code nodes")
	}
	seenDocs := map[string]bool{}
	for _, p := range n.Docs {
		if !RepoPath(p) {
			return errors.New("invalid doc path " + p)
		}
		if seenDocs[p] {
			return errors.New("duplicate doc path " + p)
		}
		seenDocs[p] = true
	}
	if len(n.Tests) != 0 && n.Kind != "code" {
		return errors.New("tests belong to code nodes")
	}
	seenTests := map[string]bool{}
	for _, p := range n.Tests {
		if !RepoPath(p) {
			return errors.New("invalid test path " + p)
		}
		if seenTests[p] {
			return errors.New("duplicate test path " + p)
		}
		seenTests[p] = true
	}
	if len(n.Tools) != 0 && n.Kind != "code" {
		return errors.New("tools belong to code nodes")
	}
	switch n.Kind {
	case "workflow":
		if len(n.Refs)+len(n.Paths)+len(n.Command) != 0 {
			return errors.New("workflow only declares steps")
		}
		if e := n.validateFlow(); e != nil {
			return e
		}
	case "business", "module":
		if len(n.Refs) != 1 || len(n.Paths)+len(n.Command)+len(n.Steps) != 0 || n.Start != "" {
			return errors.New("requires exactly one reference to the next layer")
		}
	case "code":
		if len(n.Paths) == 0 || len(n.Command) == 0 || strings.TrimSpace(n.Command[0]) == "" || len(n.Refs)+len(n.Steps) != 0 || n.Start != "" {
			return errors.New("requires paths and a command")
		}
		for _, p := range n.Paths {
			if !RepoPath(strings.TrimSuffix(p, "/")) {
				return errors.New("invalid path " + p)
			}
		}
		if len(n.Tools) > maxItems {
			return fmt.Errorf("too many tools (max %d)", maxItems)
		}
		for _, tool := range n.Tools {
			if strings.TrimSpace(tool) == "" {
				return errors.New("add nonempty tool")
			}
			if len(tool) > maxTool {
				return fmt.Errorf("tool exceeds %d bytes", maxTool)
			}
		}
	case "doc":
		if len(n.Paths) == 0 || len(n.Refs) == 0 || len(n.Command)+len(n.Steps) != 0 || n.Start != "" {
			return errors.New("doc requires paths and refs")
		}
		for _, p := range n.Paths {
			if !RepoPath(strings.TrimSuffix(p, "/")) {
				return errors.New("invalid path " + p)
			}
		}
	default:
		return errors.New("unknown kind")
	}
	return n.validateKnowledge()
}

func (n Node) field(name string) string {
	switch name {
	case "trigger":
		return n.Trigger
	case "gate":
		return n.Gate
	case "goal":
		return n.Goal
	case "accept":
		return n.Accept
	case "duty":
		return n.Duty
	case "boundary":
		return n.Boundary
	case "entry":
		return n.Entry
	case "verify":
		return n.Verify
	case "owner":
		return n.Owner
	case "review":
		return n.Review
	}
	return ""
}

// validateKnowledge requires this layer's fields and rejects any other layer's.
func (n Node) validateKnowledge() error {
	for _, l := range layers {
		for _, f := range l.fields {
			v := n.field(f)
			if l.kind != n.Kind {
				if v != "" {
					return fmt.Errorf("%s belongs to %s nodes", f, l.kind)
				}
				continue
			}
			if strings.TrimSpace(v) == "" {
				return fmt.Errorf("add nonempty %s (max %d bytes)", f, maxKnowledge)
			}
			if len(v) > maxKnowledge {
				return fmt.Errorf("%s exceeds %d bytes", f, maxKnowledge)
			}
		}
	}
	if len(n.Body) > maxBody {
		return fmt.Errorf("body exceeds %d bytes", maxBody)
	}
	return nil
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
		if m, ok := i[p]; ok {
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
	ids := []string{}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(ent.Name(), ".json"))
	}
	// 节点文件彼此独立，并发读取；结果按 id 顺序回收，保证首个错误确定。
	type readResult struct {
		node Node
		err  error
	}
	results := make([]readResult, len(ids))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(ids)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i].node, results[i].err = s.Node(ids[i])
			}
		}()
	}
	for i := range ids {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	nodes := make(map[string]Node, len(ids))
	for i, id := range ids {
		if results[i].err != nil {
			return nil, results[i].err
		}
		nodes[id] = results[i].node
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
		case "doc":
			for _, ref := range n.Refs {
				if nodes[ref].Kind != "code" {
					return nil, fmt.Errorf("%s: expected code %q", id, ref)
				}
			}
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
			output[p] = Match{Code: id, Module: mod, Business: slices.Clone(bs)}
		}
	}
	docOwners := map[string]string{}
	for _, id := range ids {
		n := nodes[id]
		if n.Kind != "doc" {
			continue
		}
		for _, p := range n.Paths {
			if prior, ok := docOwners[p]; ok {
				return nil, fmt.Errorf("doc path %q claimed by %s and %s", p, prior, id)
			}
			key := p
			if _, ok := output[key]; !ok {
				for q := p; q != "."; {
					if _, ok := output[q]; ok {
						key = q
						break
					}
					if _, ok := output[q+"/"]; ok {
						key = q + "/"
						break
					}
					q = path.Dir(q)
				}
			}
			m, ok := output[key]
			if !ok {
				return nil, fmt.Errorf("%s: doc path %q has no code owner", id, p)
			}
			docOwners[p] = id
			if !slices.Contains(m.Docs, id) {
				m.Docs = append(m.Docs, id)
				output[key] = m
			}
		}
	}
	for p, m := range output {
		if len(m.Docs) > 1 {
			slices.Sort(m.Docs)
			output[p] = m
		}
	}
	return output, nil
}
