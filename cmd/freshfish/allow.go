package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"freshfish/internal/graph"
)

// userConfigPath returns the per-user freshfish config file. It is computed on
// every call so tests can redirect the config directory with HOME/XDG_CONFIG_HOME.
func userConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "freshfish", "config.json"), nil
}

// userAllowConfig is the only field the user config file may carry. Execution
// authorization never comes from the repository: unknown fields are rejected.
type userAllowConfig struct {
	Allow []string `json:"allow"`
}

// effectiveAllowlist unions the built-in executable names, the user config
// file and the FRESHFISH_ALLOW environment variable. A missing user config is
// ignored; any decode, size-independent read or entry validation error fails.
func effectiveAllowlist() (map[string]bool, error) {
	allow := map[string]bool{
		"go":    true,
		"true":  true,
		"false": true,
	}

	path, err := userConfigPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read user config %s: %w", path, err)
		}
	} else {
		var cfg userAllowConfig
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return nil, fmt.Errorf("parse user config %s: %w", path, err)
		}
		if rest := bytes.TrimSpace(b[dec.InputOffset():]); len(rest) > 0 {
			return nil, fmt.Errorf("parse user config %s: trailing data", path)
		}
		for _, name := range cfg.Allow {
			if !graph.ValidCommandName(name) {
				return nil, fmt.Errorf("invalid allow entry %q in %s", name, path)
			}
			allow[name] = true
		}
	}

	for _, raw := range strings.Split(os.Getenv("FRESHFISH_ALLOW"), ",") {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if !graph.ValidCommandName(name) {
			return nil, fmt.Errorf("invalid FRESHFISH_ALLOW entry %q", name)
		}
		allow[name] = true
	}
	return allow, nil
}
