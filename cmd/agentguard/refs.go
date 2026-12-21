package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"

	"agentguard/internal/graph"
)

type refIssue struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type refReport struct {
	Files   int        `json:"files"`
	Links   int        `json:"links"`
	Issues  []refIssue `json:"issues"`
	Unowned []string   `json:"unowned"`
}

var (
	mdLinkPattern     = regexp.MustCompile(`\[[^\]]*\]\(\s*(?:<([^>]+)>|([^\s()]+))(?:\s+"[^"]*")?\s*\)`)
	githubLinkPattern = regexp.MustCompile(`^/[^/]+/[^/]+/(?:blob|tree)/[^/]+/(.+)$`)
)

// runRefs checks that docs declarations and Markdown links point at real repo paths.
func runRefs(ctx context.Context, s graph.Store, stdout, stderr io.Writer) int {
	files, err := gitFiles(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return runRefsWith(s, stdout, stderr, files)
}

func gitFiles(ctx context.Context) ([]string, error) {
	out, err := exec.CommandContext(ctx, "git", "-c", "core.quotePath=false", "ls-files", "--cached", "--others", "--exclude-standard", "-z").Output()
	if err != nil {
		var failed *exec.ExitError
		if errors.As(err, &failed) {
			return nil, fmt.Errorf("git ls-files: %s", strings.TrimSpace(string(failed.Stderr)))
		}
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// runRefsWith decides the gate from a file list; only gitFiles touches git.
func runRefsWith(s graph.Store, stdout, stderr io.Writer, files []string) int {
	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	bindings, err := s.DocBindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	present := map[string]bool{}
	all := make([]string, 0, len(files))
	for _, f := range files {
		if f == "" || present[f] {
			continue
		}
		if _, err := os.Stat(f); err != nil {
			continue // deleted in the working tree
		}
		present[f] = true
		all = append(all, f)
	}
	slices.Sort(all)

	issues := make([]refIssue, 0)
	unowned := make([]string, 0)
	for _, f := range all {
		if _, ok := idx.Locate(f); !ok {
			unowned = append(unowned, f)
		}
	}
	codes := make([]string, 0, len(bindings))
	for code := range bindings {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	for _, code := range codes {
		for _, d := range bindings[code] {
			if !present[d] {
				issues = append(issues, refIssue{Source: code, Target: d})
			}
		}
	}
	links := 0
	for _, f := range all {
		if !strings.EqualFold(path.Ext(f), ".md") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		for _, m := range mdLinkPattern.FindAllStringSubmatch(string(b), -1) {
			raw := m[1]
			if raw == "" {
				raw = m[2]
			}
			links++
			target, ok := repoLinkTarget(f, raw)
			if !ok {
				continue
			}
			if _, err := os.Stat(target); err != nil {
				issues = append(issues, refIssue{Source: f, Target: target})
			}
		}
	}
	slices.SortFunc(issues, func(a, b refIssue) int {
		if c := strings.Compare(a.Source, b.Source); c != 0 {
			return c
		}
		return strings.Compare(a.Target, b.Target)
	})
	slices.Sort(unowned)
	report := refReport{Files: len(all), Links: links, Issues: issues, Unowned: unowned}
	if err := json.NewEncoder(stdout).Encode(report); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	for _, i := range issues {
		fmt.Fprintf(stderr, "%s: %s\n", i.Source, i.Target)
	}
	for _, u := range unowned {
		fmt.Fprintf(stderr, "unowned: %s\n", u)
	}
	if len(issues) > 0 || len(unowned) > 0 {
		return 1
	}
	return 0
}

// repoLinkTarget maps a Markdown link to a repo-relative path; non-repo links return false.
func repoLinkTarget(source, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "/") {
		return "", false
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || (u.Hostname() != "github.com" && u.Hostname() != "www.github.com") {
			return "", false
		}
		m := githubLinkPattern.FindStringSubmatch(u.Path)
		if m == nil {
			return "", false
		}
		return path.Clean(m[1]), true
	}
	if i := strings.IndexAny(raw, "#?"); i >= 0 {
		raw = raw[:i]
	}
	if raw == "" || strings.HasPrefix(raw, "mailto:") {
		return "", false
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return "", false
	}
	p := path.Clean(path.Join(path.Dir(source), decoded))
	if p == "." || strings.HasPrefix(p, "../") {
		return "", false
	}
	return p, true
}
