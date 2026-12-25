package graph

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const IndexFile = "paths.json"

const (
	maxItems      = 128
	maxTools      = 64
	maxSummary    = 2048
	maxKnowledge  = 4096
	maxBody       = 16384
	maxTool       = 256
	maxNodeFile   = 65536
	maxConfigFile = 65536
)

// Store reads node files concurrently during Build, so FS must be safe for concurrent use.
type Store struct{ FS fs.FS }
type Node struct {
	Kind      string          `json:"kind"`
	Summary   string          `json:"summary"`
	Trigger   string          `json:"trigger,omitempty"`
	Gate      string          `json:"gate,omitempty"`
	Goal      string          `json:"goal,omitempty"`
	Accept    string          `json:"accept,omitempty"`
	Duty      string          `json:"duty,omitempty"`
	Boundary  string          `json:"boundary,omitempty"`
	Entry     string          `json:"entry,omitempty"`
	Verify    string          `json:"verify,omitempty"`
	Owner     string          `json:"owner,omitempty"`
	Review    string          `json:"review,omitempty"`
	Body      string          `json:"body,omitempty"`
	Tools     []string        `json:"tools,omitempty"`
	Docs      []string        `json:"docs,omitempty"`
	Tests     []string        `json:"tests,omitempty"`
	Refs      []string        `json:"refs,omitempty"`
	Paths     []string        `json:"paths,omitempty"`
	Command   []string        `json:"command,omitempty"`
	DependsOn []string        `json:"dependsOn,omitempty"`
	Dir       string          `json:"dir,omitempty"`
	Timeout   string          `json:"timeout,omitempty"`
	Start     string          `json:"start,omitempty"`
	Steps     map[string]Step `json:"steps,omitempty"`

	// id is the node file name; docsPresent/testsPresent record whether the
	// corresponding JSON keys existed, even when their value is an empty array.
	id           string
	docsPresent  bool
	testsPresent bool
}

type Step struct {
	Business string `json:"business"`
	Code     string `json:"code"`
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
func readBytes(s Store, name string, limit int64) ([]byte, error) {
	info, err := fs.Stat(s.FS, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%s: invalid file or size exceeds %d bytes", name, limit)
	}
	b, err := fs.ReadFile(s.FS, name)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s: exceeds size limit", name)
	}
	return b, nil
}

// decodeJSON strictly decodes one JSON value: unknown fields and trailing
// bytes after the value are rejected.
func decodeJSON(b []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if rest := bytes.TrimSpace(b[d.InputOffset():]); len(rest) > 0 {
		return errors.New("trailing data")
	}
	return nil
}

func read[T any](s Store, name string, limit int64) (T, error) {
	var out T
	b, err := readBytes(s, name, limit)
	if err != nil {
		return out, err
	}
	if err := decodeJSON(b, &out); err != nil {
		return out, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

func (s Store) Node(id string) (Node, error) {
	if !ID(id) {
		return Node{}, fmt.Errorf("invalid node ID %q", id)
	}
	file := "nodes/" + id + ".json"
	b, err := readBytes(s, file, maxNodeFile)
	if err != nil {
		return Node{}, err
	}
	// Key presence is checked on the raw object: an explicit empty array
	// counts as declared, while a missing key must fail validation.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		return Node{}, fmt.Errorf("%s: %w", file, err)
	}
	var n Node
	if err := decodeJSON(b, &n); err != nil {
		return Node{}, fmt.Errorf("%s: %w", file, err)
	}
	n.id = id
	if _, ok := keys["docs"]; ok {
		n.docsPresent = true
	}
	if _, ok := keys["tests"]; ok {
		n.testsPresent = true
	}
	if e := n.validate(); e != nil {
		return Node{}, fmt.Errorf("%s: %w", file, e)
	}
	return n, nil
}

// validate checks one node definition on its own; cross-node references belong to Build.
func (n Node) validate() error {
	if strings.TrimSpace(n.Summary) == "" || len(n.Summary) > maxSummary {
		return fmt.Errorf("add a nonempty summary (max %d bytes)", maxSummary)
	}
	if len(n.Refs) > maxItems || len(n.Steps) > maxItems || len(n.Paths) > maxItems ||
		len(n.Command) > maxItems || len(n.Docs) > maxItems || len(n.Tests) > maxItems ||
		len(n.DependsOn) > maxItems {
		return errors.New("too many entries")
	}
	for _, ref := range n.Refs {
		if !ID(ref) {
			return errors.New("invalid reference " + ref)
		}
	}
	if n.Kind == "code" && (!n.docsPresent || !n.testsPresent) {
		return errors.New("code requires docs and tests keys (use empty arrays to declare none)")
	}
	seenDep := map[string]bool{}
	for _, dep := range n.DependsOn {
		if !ID(dep) {
			return errors.New("invalid dependsOn reference " + dep)
		}
		if dep == n.id {
			return errors.New("dependsOn must not reference the node itself")
		}
		if seenDep[dep] {
			return errors.New("duplicate dependsOn reference " + dep)
		}
		seenDep[dep] = true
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
	case "business":
		if len(n.Refs) != 1 || len(n.Paths)+len(n.Command)+len(n.Steps) != 0 || n.Start != "" {
			return errors.New("business requires exactly one module reference")
		}
	case "module":
		if len(n.Refs) < 1 || len(n.Paths)+len(n.Command)+len(n.Steps) != 0 || n.Start != "" {
			return errors.New("module requires 1..128 code references")
		}
	case "code":
		if len(n.Paths) == 0 || len(n.Refs)+len(n.Steps) != 0 || n.Start != "" {
			return errors.New("code requires paths")
		}
		for _, p := range n.Paths {
			if !RepoPath(strings.TrimSuffix(p, "/")) {
				return errors.New("invalid path " + p)
			}
		}
		if len(n.Command) > 0 && !ValidCommandName(n.Command[0]) {
			return fmt.Errorf("invalid command name %q", n.Command[0])
		}
		if n.Dir != "" && !RepoPath(n.Dir) {
			return fmt.Errorf("invalid dir %q", n.Dir)
		}
		if n.Timeout != "" {
			d, err := time.ParseDuration(n.Timeout)
			if err != nil || d <= 0 {
				return fmt.Errorf("invalid timeout %q", n.Timeout)
			}
		}
		if len(n.Tools) > maxTools {
			return fmt.Errorf("too many tools (max %d)", maxTools)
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
	// Repository config is validated before any cross-node reference check;
	// a missing config file is the zero value and is valid.
	if _, err := s.Config(); err != nil {
		return nil, err
	}
	// module refs form the code→module ownership map. Every code must have
	// exactly one owner; businesses map to their owning module.
	modules := map[string]string{}
	businesses := map[string][]string{}
	for _, id := range ids {
		n := nodes[id]
		switch n.Kind {
		case "business":
			ref := n.Refs[0]
			if nodes[ref].Kind != "module" {
				return nil, fmt.Errorf("%s: expected module %q", id, ref)
			}
			businesses[ref] = append(businesses[ref], id)
		case "module":
			for _, codeID := range n.Refs {
				if nodes[codeID].Kind != "code" {
					return nil, fmt.Errorf("%s: expected code %q", id, codeID)
				}
				if prior := modules[codeID]; prior != "" {
					return nil, fmt.Errorf("%s: code %q already owned by %s", id, codeID, prior)
				}
				modules[codeID] = id
			}
		case "doc":
			for _, ref := range n.Refs {
				if nodes[ref].Kind != "code" {
					return nil, fmt.Errorf("%s: expected code %q", id, ref)
				}
			}
		case "code":
			for _, dep := range n.DependsOn {
				if nodes[dep].Kind != "code" {
					return nil, fmt.Errorf("%s: dependsOn %q must reference a code node", id, dep)
				}
			}
		}
	}
	// Workflow steps select a code owned by the step's business module and
	// that code must declare a command. Steps are checked in id order so the
	// first error is deterministic.
	for _, id := range ids {
		n := nodes[id]
		if n.Kind != "workflow" {
			continue
		}
		stepIDs := make([]string, 0, len(n.Steps))
		for sid := range n.Steps {
			stepIDs = append(stepIDs, sid)
		}
		slices.Sort(stepIDs)
		for _, sid := range stepIDs {
			step := n.Steps[sid]
			bn, ok := nodes[step.Business]
			if !ok || bn.Kind != "business" {
				return nil, fmt.Errorf("%s: step %s: expected business %q", id, sid, step.Business)
			}
			if step.Code == "" {
				return nil, fmt.Errorf("%s: step %s: missing code", id, sid)
			}
			cn, ok := nodes[step.Code]
			if !ok || cn.Kind != "code" {
				return nil, fmt.Errorf("%s: step %s: expected code %q", id, sid, step.Code)
			}
			moduleID := bn.Refs[0]
			if modules[step.Code] != moduleID {
				return nil, fmt.Errorf("%s: step %s: code %q is not owned by module %q", id, sid, step.Code, moduleID)
			}
			if len(cn.Command) == 0 || strings.TrimSpace(cn.Command[0]) == "" {
				return nil, fmt.Errorf("%s: step %s: code %q requires a nonempty command", id, sid, step.Code)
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
	loc, err := NewLocator(output)
	if err != nil {
		return nil, err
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
			key, m, ok := loc.locateDeclared(p)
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
