package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"freshfish/internal/graph"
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
	Unbound []string   `json:"unbound"`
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
	return runRefsWith(s, stdout, stderr, files, gitRepoSlug(ctx))
}

// runRefsWith decides the gate from a file list; only the git helpers touch git.
func runRefsWith(s graph.Store, stdout, stderr io.Writer, files []string, repoSlug string) int {
	cfg, err := s.Config()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	ignores := make([]graph.Pattern, 0, len(cfg.Ignore))
	for _, raw := range cfg.Ignore {
		p, err := graph.CompilePattern(raw)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		ignores = append(ignores, p)
	}
	idx, err := s.Index()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	loc, err := graph.NewLocator(idx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	bindings, testBindings, err := s.Bindings()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	boundDocs := map[string]bool{}
	for _, paths := range bindings {
		for _, d := range paths {
			boundDocs[d] = true
		}
	}
	present := map[string]bool{}
	presentAll := make([]string, 0, len(files))
	for _, f := range files {
		if f == "" || present[f] {
			continue
		}
		if _, err := os.Stat(f); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue // deleted in the working tree
			}
			fmt.Fprintln(stderr, err)
			return 2
		}
		present[f] = true
		presentAll = append(presentAll, f)
	}
	// ignore only narrows the refs scan set; declaration existence checks
	// below keep using presentAll (via present) and are unaffected.
	all := make([]string, 0, len(presentAll))
	for _, f := range presentAll {
		ignored := false
		for _, p := range ignores {
			if p.Match(f) {
				ignored = true
				break
			}
		}
		if !ignored {
			all = append(all, f)
		}
	}
	slices.Sort(all)

	issues := make([]refIssue, 0)
	unowned := make([]string, 0)
	for _, f := range all {
		if _, ok := loc.Locate(f); !ok {
			unowned = append(unowned, f)
		}
	}
	unbound := make([]string, 0)
	for _, f := range all {
		if strings.EqualFold(path.Ext(f), ".md") && !boundDocs[f] {
			unbound = append(unbound, f)
		}
	}
	codeSet := map[string]bool{}
	for code := range bindings {
		codeSet[code] = true
	}
	for code := range testBindings {
		codeSet[code] = true
	}
	codes := make([]string, 0, len(codeSet))
	for code := range codeSet {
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
	for _, code := range codes {
		for _, t := range testBindings[code] {
			if !present[t] {
				issues = append(issues, refIssue{Source: code, Target: t})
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
		src := stripMarkdownCode(b)
		for _, m := range mdLinkPattern.FindAllSubmatch(src, -1) {
			raw := string(m[1])
			if raw == "" {
				raw = string(m[2])
			}
			links++
			target, ok := repoLinkTarget(f, raw, repoSlug, cfg.DocsSiteRoot)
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
	slices.Sort(unbound)
	report := refReport{Files: len(all), Links: links, Issues: issues, Unowned: unowned, Unbound: unbound}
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
	for _, u := range unbound {
		fmt.Fprintf(stderr, "unbound: %s\n", u)
	}
	if len(issues) > 0 || len(unowned) > 0 || len(unbound) > 0 {
		return 1
	}
	return 0
}

// repoLinkTarget maps a Markdown link to a repo-relative path; non-repo links return false.
// A site-root link (leading "/") resolves under siteRoot only when siteRoot is
// configured; otherwise it is treated as a non-repo link and skipped.
func repoLinkTarget(source, raw, repoSlug, siteRoot string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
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
		slug := strings.TrimPrefix(u.Path, "/")
		slug = strings.Join(strings.Split(slug, "/")[:2], "/")
		if repoSlug != "" && !strings.EqualFold(slug, repoSlug) {
			return "", false // foreign repository; not our link to check
		}
		target := path.Clean(m[1])
		if !isSafeRepoPath(target) {
			return "", false
		}
		return target, true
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
	if strings.HasPrefix(decoded, "/") {
		if siteRoot == "" {
			return "", false // site-root links are not checked without a configured docs root
		}
		// Site-root link (e.g. /guide/hooks) resolves under the configured docs root.
		rel := strings.TrimPrefix(decoded, "/")
		base := path.Join(siteRoot, rel)
		if !isSafeRepoPath(base) {
			return "", false
		}
		if path.Ext(base) == "" {
			base += ".md"
		}
		return base, true
	}
	p := path.Clean(path.Join(path.Dir(source), decoded))
	if !isSafeRepoPath(p) {
		return "", false
	}
	return p, true
}

// isSafeRepoPath rejects paths that could escape the repo or are not valid repo paths.
func isSafeRepoPath(p string) bool {
	if !graph.RepoPath(p) {
		return false
	}
	for _, seg := range strings.Split(strings.ReplaceAll(p, "\\", "/"), "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}
