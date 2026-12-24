package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestParseSizes(t *testing.T) {
	got, err := parseSizes("10, 50,200")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []int{10, 50, 200}) {
		t.Fatalf("got %v", got)
	}
	for _, bad := range []string{"", "0", "x", "10,-1"} {
		if _, err := parseSizes(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestMeasureParallel(t *testing.T) {
	samples, err := measure("true", "", nil, 8, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 8 {
		t.Fatalf("got %d samples", len(samples))
	}
	for _, d := range samples {
		if d <= 0 {
			t.Fatalf("nonpositive duration %v", d)
		}
	}
}

func TestSummarize(t *testing.T) {
	samples := []time.Duration{4 * time.Millisecond, 1 * time.Millisecond, 3 * time.Millisecond, 2 * time.Millisecond}
	got := summarize(samples)
	if got.min != time.Millisecond || got.max != 4*time.Millisecond || got.avg != 2500*time.Microsecond {
		t.Fatalf("got %+v", got)
	}
	if got.p50 != 2*time.Millisecond || got.p95 != 4*time.Millisecond {
		t.Fatalf("percentiles: %+v", got)
	}
	if samples[0] != 4*time.Millisecond {
		t.Fatal("summarize mutated caller samples")
	}
}

func TestSummarizePercentiles(t *testing.T) {
	ms := func(n int) []time.Duration {
		out := make([]time.Duration, n)
		for i := range out {
			out[i] = time.Duration(i+1) * time.Millisecond
		}
		return out
	}
	tests := []struct {
		name string
		n    int
		p50  time.Duration
		p95  time.Duration
	}{
		{"single", 1, 1 * time.Millisecond, 1 * time.Millisecond},
		{"two", 2, 1 * time.Millisecond, 2 * time.Millisecond},
		{"three", 3, 2 * time.Millisecond, 3 * time.Millisecond},
		{"four", 4, 2 * time.Millisecond, 4 * time.Millisecond},
		{"ten", 10, 5 * time.Millisecond, 10 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := summarize(ms(tt.n))
			if got.p50 != tt.p50 || got.p95 != tt.p95 {
				t.Fatalf("p50=%v p95=%v, want p50=%v p95=%v", got.p50, got.p95, tt.p50, tt.p95)
			}
		})
	}
}

func TestRunOnceExitCodes(t *testing.T) {
	if err := runOnce("sh", "", []string{"-c", "exit 0"}); err != nil {
		t.Fatalf("success must pass: %v", err)
	}
	if err := runOnce("sh", "", []string{"-c", "exit 1"}); err != nil {
		t.Fatalf("business exit code 1 must be swallowed: %v", err)
	}
	if err := runOnce("sh", "", []string{"-c", "exit 2"}); err == nil {
		t.Fatal("usage exit code 2 must be reported as an error")
	}
}

// Error paths must propagate to the caller so deferred cleanup (temp dirs) runs.
func TestErrorPropagationAPI(t *testing.T) {
	var _ func([]string) error = runCLI
	var _ func([]string) error = runScale
	var _ func(string, int, string) (string, error) = genGraph
	var _ func(string, any) error = writeJSON
}

func TestRunScaleCleansUpOnError(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	bin := filepath.Join(tmp, "missing-binary")
	if err := runScale([]string{"-bin", bin, "-sizes", "1"}); err == nil {
		t.Fatal("expected error from invalid binary")
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Fatalf("temp dir not cleaned: %s", e.Name())
	}
}
