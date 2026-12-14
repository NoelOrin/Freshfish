// Package route loads the context documents for a repository-relative task path.
package route

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var ErrNoMatch = errors.New("no context route matches")

type Document struct {
	Path, Content string
}

func Load(root, target string) ([]Document, error) {
	target, err := localPath(target)
	if err != nil {
		return nil, err
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer repo.Close()
	// A new file may not exist yet, but its existing ancestors must stay in the repo.
	for path := target; ; path = filepath.Dir(path) {
		if _, err := repo.Stat(path); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) || path == "." {
			return nil, fmt.Errorf("invalid route target %q: %w", target, err)
		}
	}
	index, err := fs.ReadFile(repo.FS(), "AGENTS.md")
	if err != nil {
		return nil, err
	}
	paths, err := selectDocuments(string(index), target)
	if err != nil {
		return nil, err
	}
	docs := make([]Document, 0, len(paths))
	for _, path := range paths {
		data, err := fs.ReadFile(repo.FS(), filepath.ToSlash(path))
		if err != nil {
			return nil, fmt.Errorf("read context %s: %w", filepath.ToSlash(path), err)
		}
		docs = append(docs, Document{filepath.ToSlash(path), string(data)})
	}
	return docs, nil
}

func localPath(path string) (string, error) {
	path = filepath.FromSlash(path)
	if !filepath.IsLocal(path) || strings.ContainsAny(path, "\r\n\x00") {
		return "", fmt.Errorf("invalid repository-relative path %q", path)
	}
	return filepath.Clean(path), nil
}

func selectDocuments(index, target string) ([]string, error) {
	lines := strings.Split(index, "\n")
	heading := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "## Context routes" {
			if heading != -1 {
				return nil, errors.New("AGENTS.md: duplicate Context routes heading")
			}
			heading = i
		}
	}
	if heading == -1 {
		return nil, errors.New("AGENTS.md: missing Context routes heading")
	}
	i := heading + 1
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i+1 >= len(lines) || cells(lines[i]) != [4]string{"Path", "Lessons", "Style", "Contract"} {
		return nil, errors.New("AGENTS.md: expected Path | Lessons | Style | Contract table")
	}
	for _, cell := range cells(lines[i+1]) {
		if len(cell) < 3 || strings.Trim(cell, "-") != "" {
			return nil, errors.New("AGENTS.md: invalid route table separator")
		}
	}
	seen := map[string]bool{}
	best := ""
	var selected []string
	for i += 2; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
		row := cells(lines[i])
		for j, cell := range row {
			path, err := localPath(cell)
			if err != nil || (j > 0 && filepath.Ext(path) != ".md") {
				return nil, fmt.Errorf("AGENTS.md:%d: invalid route cell %q", i+1, cell)
			}
			row[j] = path
		}
		dir := row[0]
		if seen[dir] {
			return nil, fmt.Errorf("AGENTS.md:%d: duplicate route %q", i+1, dir)
		}
		seen[dir] = true
		if dir == "." || target == dir || strings.HasPrefix(target, dir+string(filepath.Separator)) {
			if best == "" || (dir != "." && (best == "." || len(dir) > len(best))) {
				best, selected = dir, row[1:]
			}
		}
	}
	if len(seen) == 0 {
		return nil, errors.New("AGENTS.md: empty route table")
	}
	if selected == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoMatch, filepath.ToSlash(target))
	}
	return selected, nil
}

func cells(line string) [4]string {
	line = strings.TrimSpace(line)
	if len(line) < 2 || line[0] != '|' || line[len(line)-1] != '|' {
		return [4]string{}
	}
	fields := strings.Split(line[1:len(line)-1], "|")
	if len(fields) != 4 {
		return [4]string{}
	}
	return [4]string{strings.TrimSpace(fields[0]), strings.TrimSpace(fields[1]), strings.TrimSpace(fields[2]), strings.TrimSpace(fields[3])}
}
