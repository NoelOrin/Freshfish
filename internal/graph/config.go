package graph

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode"
)

// Config is the optional repository-level configuration read from
// .freshfish/config.json. Execution authorization (allowlist) never belongs
// here: unknown fields are rejected so an allow key fails loudly.
type Config struct {
	Ignore       []string `json:"ignore,omitempty"`
	DocsSiteRoot string   `json:"docsSiteRoot,omitempty"`
	BaseRef      string   `json:"baseRef,omitempty"`
}

// Config reads and strictly validates .freshfish/config.json. A missing file
// yields the zero configuration; any decode, size or semantic error is
// returned.
func (s Store) Config() (Config, error) {
	var c Config
	b, err := readBytes(s, "config.json", maxConfigFile)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return c, nil
		}
		return c, err
	}
	if err := decodeJSON(b, &c); err != nil {
		return Config{}, fmt.Errorf("config.json: %w", err)
	}
	if len(c.Ignore) > maxItems {
		return Config{}, fmt.Errorf("config.json: too many ignore patterns (max %d)", maxItems)
	}
	for _, pattern := range c.Ignore {
		if _, err := CompilePattern(pattern); err != nil {
			return Config{}, fmt.Errorf("config.json: %w", err)
		}
	}
	if c.DocsSiteRoot != "" && !RepoPath(c.DocsSiteRoot) {
		return Config{}, fmt.Errorf("config.json: invalid docsSiteRoot %q", c.DocsSiteRoot)
	}
	if c.BaseRef != "" && strings.TrimSpace(c.BaseRef) == "" {
		return Config{}, errors.New("config.json: baseRef must not be blank")
	}
	return c, nil
}

// ValidCommandName reports whether name is a bare executable name: nonempty,
// not "." or "..", and without path separators, whitespace or NUL bytes.
// Dots inside a name (e.g. "a.b") are allowed.
func ValidCommandName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		if r == 0 || r == '/' || r == '\\' || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
