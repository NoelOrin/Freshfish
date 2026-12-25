package main

import (
	"os"
	"path/filepath"
	"testing"
)

// isolateUserConfig points the user config directory and the env allowlist at
// an empty temp HOME so the real user's freshfish/config.json and
// FRESHFISH_ALLOW cannot affect tests.
func isolateUserConfig(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("FRESHFISH_ALLOW", "")
}

func TestEffectiveAllowlistDefaults(t *testing.T) {
	isolateUserConfig(t)
	got, err := effectiveAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"go": true, "true": true, "false": true}
	if len(got) != len(want) {
		t.Fatalf("allowlist = %v, want %v", got, want)
	}
	for name := range want {
		if !got[name] {
			t.Errorf("missing built-in %q in %v", name, got)
		}
	}
}

func TestEffectiveAllowlistUserConfig(t *testing.T) {
	cases := []struct {
		name    string
		content string // empty means no config file is written
		want    []string
		wantErr bool
	}{
		{name: "adds names", content: `{"allow":["npm","node"]}`, want: []string{"npm", "node"}},
		{name: "missing file is ignored", content: "", want: nil},
		{name: "invalid path separator", content: `{"allow":["bad/name"]}`, wantErr: true},
		{name: "invalid whitespace", content: `{"allow":[" npm "]}`, wantErr: true},
		{name: "dot", content: `{"allow":["."]}`, wantErr: true},
		{name: "unknown field", content: `{"allow":["npm"],"extra":1}`, wantErr: true},
		{name: "bad json", content: `{not json`, wantErr: true},
		{name: "trailing data", content: `{"allow":["npm"]} {}`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateUserConfig(t)
			path, err := userConfigPath()
			if err != nil {
				t.Fatal(err)
			}
			if tc.content != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := effectiveAllowlist()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got allowlist %v", tc.content, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			for _, name := range append([]string{"go", "true", "false"}, tc.want...) {
				if !got[name] {
					t.Errorf("missing %q in %v", name, got)
				}
			}
			if len(got) != 3+len(tc.want) {
				t.Errorf("allowlist = %v, want %d entries", got, 3+len(tc.want))
			}
		})
	}
}

func TestEffectiveAllowlistEnv(t *testing.T) {
	isolateUserConfig(t)
	t.Setenv("FRESHFISH_ALLOW", "npm, node,, cargo")
	got, err := effectiveAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go", "true", "false", "npm", "node", "cargo"} {
		if !got[name] {
			t.Errorf("missing %q in %v", name, got)
		}
	}
	if len(got) != 6 {
		t.Fatalf("allowlist = %v, want exactly 6 entries", got)
	}

	for _, raw := range []string{
		"npm,bad/name",
		"npm node",
		"../x",
		"..",
		".",
		"bad\\name",
	} {
		t.Run("invalid/"+raw, func(t *testing.T) {
			isolateUserConfig(t)
			t.Setenv("FRESHFISH_ALLOW", raw)
			if _, err := effectiveAllowlist(); err == nil {
				t.Fatalf("expected error for FRESHFISH_ALLOW=%q", raw)
			}
		})
	}
}
