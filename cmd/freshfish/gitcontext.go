package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// gitContext fixes the work tree and git directory for every git invocation so
// repository-local hooks, fsmonitor and configuration cannot alter gate reads.
type gitContext struct {
	root, gitDir string
}

var gitCache = struct {
	sync.Mutex
	byDir map[string]struct {
		g   *gitContext
		err error
	}
}{byDir: map[string]struct {
	g   *gitContext
	err error
}{}}

// cachedGit resolves the repository once per current directory per process.
func cachedGit(ctx context.Context) (*gitContext, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("git: current directory: %w", err)
	}
	gitCache.Lock()
	defer gitCache.Unlock()
	if hit, ok := gitCache.byDir[dir]; ok {
		return hit.g, hit.err
	}
	g, err := resolveGit(ctx)
	gitCache.byDir[dir] = struct {
		g   *gitContext
		err error
	}{g, err}
	return g, err
}

func safeGitFlags() []string {
	return []string{
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.fsmonitor=false",
		"-c", "core.quotePath=false",
	}
}

func resolveGit(ctx context.Context) (*gitContext, error) {
	argv := append([]string{"git"}, safeGitFlags()...)
	argv = append(argv, "rev-parse", "--show-toplevel", "--absolute-git-dir")
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, wrapGitError("rev-parse --show-toplevel --absolute-git-dir", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 || lines[0] == "" || lines[1] == "" {
		return nil, errors.New("git rev-parse: unexpected repository layout")
	}
	return &gitContext{root: lines[0], gitDir: lines[1]}, nil
}

func wrapGitError(sub string, err error) error {
	var failed *exec.ExitError
	if errors.As(err, &failed) {
		msg := strings.TrimSpace(string(failed.Stderr))
		msg = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(msg, "fatal: "), "fatal:"))
		if msg == "" {
			msg = failed.Error()
		}
		return fmt.Errorf("git %s: %s", sub, msg)
	}
	return fmt.Errorf("git %s: %w", sub, err)
}

func (g *gitContext) run(ctx context.Context, args ...string) ([]byte, error) {
	argv := append([]string{"git"}, safeGitFlags()...)
	argv = append(argv, "--git-dir", g.gitDir, "--work-tree", g.root)
	argv = append(argv, args...)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = g.root
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, wrapGitError(strings.Join(args, " "), err)
	}
	return out, nil
}

func splitNames(out []byte) []string {
	var paths []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// filterGenerated removes per-code confirmation records from change sets.
// The full git file list (gitFiles) is intentionally not filtered: digest
// computation excludes confirmation paths itself.
func filterGenerated(paths []string) []string {
	result := make([]string, 0, len(paths))
	for _, p := range paths {
		if !isConfirmationPath(p) {
			result = append(result, p)
		}
	}
	return result
}

func (g *gitContext) files(ctx context.Context) ([]string, error) {
	out, err := g.run(ctx, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	return splitNames(out), nil
}

func (g *gitContext) head(ctx context.Context) (string, error) {
	out, err := g.run(ctx, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (g *gitContext) changed(ctx context.Context, base string) ([]string, error) {
	diff, err := g.run(ctx, "diff", "--merge-base", base, "--no-renames", "--name-only", "-z")
	if err != nil {
		return nil, err
	}
	others, err := g.run(ctx, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	return filterGenerated(append(splitNames(diff), splitNames(others)...)), nil
}

func (g *gitContext) staged(ctx context.Context) ([]string, error) {
	out, err := g.run(ctx, "diff", "--cached", "--no-renames", "--name-only", "-z")
	if err != nil {
		return nil, err
	}
	return filterGenerated(splitNames(out)), nil
}

func (g *gitContext) repoSlug(ctx context.Context) string {
	out, err := g.run(ctx, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return parseRepoSlug(strings.TrimSpace(string(out)))
}

// parseRepoSlug returns owner/repo for github.com remotes and "" otherwise.
func parseRepoSlug(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var p string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
			return ""
		}
		p = strings.TrimPrefix(u.Path, "/")
	} else {
		i := strings.Index(raw, ":")
		if i < 0 {
			return ""
		}
		host := raw[:i]
		if at := strings.LastIndex(host, "@"); at >= 0 {
			host = host[at+1:]
		}
		if !strings.EqualFold(host, "github.com") {
			return ""
		}
		p = strings.TrimPrefix(raw[i+1:], "/")
	}
	p = strings.TrimSuffix(p, ".git")
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

// Package-level entrypoints keep the existing test seams while routing every
// git process through one cached gitContext.

func gitChanged(ctx context.Context, base string) ([]string, error) {
	g, err := cachedGit(ctx)
	if err != nil {
		return nil, err
	}
	return g.changed(ctx, base)
}

func gitStaged(ctx context.Context) ([]string, error) {
	g, err := cachedGit(ctx)
	if err != nil {
		return nil, err
	}
	return g.staged(ctx)
}

func stagedChanged(ctx context.Context, _ string) ([]string, error) {
	return gitStaged(ctx)
}

func gitFiles(ctx context.Context) ([]string, error) {
	g, err := cachedGit(ctx)
	if err != nil {
		return nil, err
	}
	return g.files(ctx)
}

func gitHead(ctx context.Context) (string, error) {
	g, err := cachedGit(ctx)
	if err != nil {
		return "", err
	}
	return g.head(ctx)
}

func gitRepoSlug(ctx context.Context) string {
	g, err := cachedGit(ctx)
	if err != nil {
		return ""
	}
	return g.repoSlug(ctx)
}

// gitUpstream reports the current branch's symbolic upstream (e.g.
// origin/main). Any git failure, including a branch without an upstream,
// yields ok=false so --auto can fall through to config.baseRef.
func gitUpstream(ctx context.Context) (string, bool) {
	g, err := cachedGit(ctx)
	if err != nil {
		return "", false
	}
	out, err := g.run(ctx, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if err != nil {
		return "", false
	}
	name := strings.TrimSpace(string(out))
	if name == "" {
		return "", false
	}
	return name, true
}
