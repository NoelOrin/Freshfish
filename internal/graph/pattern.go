package graph

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Pattern is a compiled code path matcher. A pattern without wildcards is
// either an exact file path (no trailing slash) or a directory prefix
// (trailing slash); patterns containing * or ? are glob expressions.
type Pattern struct {
	raw      string
	literal  bool
	dir      bool
	re       *regexp.Regexp
	literals int // number of non-wildcard runes, used for glob precedence
}

// CompilePattern parses a path pattern. An empty pattern is rejected.
func CompilePattern(raw string) (Pattern, error) {
	if raw == "" {
		return Pattern{}, errors.New("empty path pattern")
	}
	p := Pattern{raw: raw}
	if !strings.ContainsAny(raw, "*?") {
		p.literal = true
		p.dir = strings.HasSuffix(raw, "/")
		return p, nil
	}
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(raw); {
		switch {
		case strings.HasPrefix(raw[i:], "**/"):
			// **/ matches zero or more leading directories.
			b.WriteString("(?:.*/)?")
			i += 3
		case strings.HasPrefix(raw[i:], "**"):
			// ** matches any sequence, including slashes.
			b.WriteString(".*")
			i += 2
		case raw[i] == '*':
			b.WriteString("[^/]*")
			i++
		case raw[i] == '?':
			b.WriteString("[^/]")
			i++
		default:
			b.WriteString(regexp.QuoteMeta(string(raw[i])))
			i++
		}
	}
	b.WriteByte('$')
	re, err := regexp.Compile(b.String())
	if err != nil {
		return Pattern{}, fmt.Errorf("invalid path pattern %q: %w", raw, err)
	}
	p.re = re
	p.literals = countLiteralRunes(raw)
	return p, nil
}

func countLiteralRunes(raw string) int {
	n := 0
	for _, r := range raw {
		if r != '*' && r != '?' {
			n++
		}
	}
	return n
}

// Match reports whether file is anchored-matched by the pattern.
func (p Pattern) Match(file string) bool {
	if p.literal {
		if p.dir {
			return strings.HasPrefix(file, p.raw)
		}
		return file == p.raw
	}
	return p.re.MatchString(file)
}

type locEntry struct {
	key     string
	match   Match
	pattern Pattern
}

// Locator resolves repository-relative file paths to their owning index key
// using exact-file, longest-directory-prefix and glob precedence.
type Locator struct {
	exact map[string]Match
	dirs  []locEntry
	globs []locEntry
}

// NewLocator compiles every index key and classifies it into exact files,
// directory prefixes and globs.
func NewLocator(idx Index) (*Locator, error) {
	l := &Locator{exact: make(map[string]Match, len(idx))}
	for key, m := range idx {
		p, err := CompilePattern(key)
		if err != nil {
			return nil, err
		}
		e := locEntry{key: key, match: m, pattern: p}
		switch {
		case p.literal && !p.dir:
			l.exact[key] = m
		case p.literal && p.dir:
			l.dirs = append(l.dirs, e)
		default:
			l.globs = append(l.globs, e)
		}
	}
	// Longest directory prefix wins; ties cannot both prefix the same file.
	slices.SortFunc(l.dirs, func(a, b locEntry) int {
		if c := len(b.key) - len(a.key); c != 0 {
			return c
		}
		return strings.Compare(a.key, b.key)
	})
	// Glob precedence: more literal characters, then longer pattern, then
	// lexicographically smaller pattern.
	slices.SortFunc(l.globs, func(a, b locEntry) int {
		if c := b.pattern.literals - a.pattern.literals; c != 0 {
			return c
		}
		if c := len(b.key) - len(a.key); c != 0 {
			return c
		}
		return strings.Compare(a.key, b.key)
	})
	return l, nil
}

// Locate returns the owning match for a repository-relative path. Paths that
// are not valid RepoPath values (including empty and parent traversal) miss.
func (l *Locator) Locate(p string) (Match, bool) {
	_, m, ok := l.LocateKey(p)
	return m, ok
}

// LocateKey returns the actual index pattern key that owns p together with its
// match.
func (l *Locator) LocateKey(p string) (string, Match, bool) {
	if !RepoPath(p) {
		return "", Match{}, false
	}
	return l.match(p)
}

// locateDeclared resolves a doc-node path declaration. Unlike file lookups, a
// declared directory may end in "/"; such paths match directory prefixes and
// globs but are never treated as files by the public Locate API.
func (l *Locator) locateDeclared(p string) (string, Match, bool) {
	if RepoPath(p) || strings.HasSuffix(p, "/") {
		return l.match(p)
	}
	return "", Match{}, false
}

func (l *Locator) match(p string) (string, Match, bool) {
	if m, ok := l.exact[p]; ok {
		return p, m, true
	}
	for _, e := range l.dirs {
		if e.pattern.Match(p) {
			return e.key, e.match, true
		}
	}
	for _, e := range l.globs {
		if e.pattern.Match(p) {
			return e.key, e.match, true
		}
	}
	return "", Match{}, false
}
