package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestGraphRepository(t *testing.T) {
	t.Chdir("../..")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"locate", "cmd/agentguard/new.go"}, `"module":"module.cli"`},
		{[]string{"show", "module.cli"}, `"kind":"module"`},
		{[]string{"graph", "delivery.verify"}, "flowchart TD"},
		{[]string{"check"}, ""},
	} {
		var out, stderr bytes.Buffer
		if code := run(tc.args, &out, &stderr); code != 0 || !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%v: %d, %q, %q", tc.args, code, out.String(), stderr.String())
		}
	}
}

func TestStoredDeliveryDiagram(t *testing.T) {
	t.Chdir("../..")
	const file = ".agentguard/delivery.verify.mmd"
	stored, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"graph", "delivery.verify"}, &out, &stderr); code != 0 {
		t.Fatalf("graph: exit %d: %s", code, &stderr)
	}
	if !bytes.Equal(stored, out.Bytes()) {
		t.Fatalf("%s is stale; regenerate with agentguard graph delivery.verify", file)
	}
}
