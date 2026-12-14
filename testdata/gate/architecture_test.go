package architecture

import (
	"os/exec"
	"testing"
)

// Run from a dedicated architecture/ package directly below the module root.
func TestArchitecture(t *testing.T) {
	cmd := exec.Command("agentguard", "check", "./...")
	cmd.Dir = ".."
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("agentguard check: %v\n%s", err, output)
	}
}
