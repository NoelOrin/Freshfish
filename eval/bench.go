// Command bench measures agentguard CLI latency and graph-scale behavior.
// Development-only evaluation tool; see eval/README.md.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type row struct {
	name string
	ms   [5]string
}

type stats struct{ min, avg, p50, p95, max time.Duration }

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "cli":
		err = runCLI(os.Args[2:])
	case "scale":
		err = runScale(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: go run ./eval <cli|scale> [flags]")
	fmt.Fprintln(os.Stderr, "  cli   - wall-clock latency of read-only CLI subcommands")
	fmt.Fprintln(os.Stderr, "  scale - locate/index/check over synthetic graphs")
}

func runCLI(args []string) error {
	fs := flag.NewFlagSet("cli", flag.ExitOnError)
	bin := fs.String("bin", "", "path to a built agentguard binary (required)")
	runs := fs.Int("runs", 30, "measured iterations per command")
	warmup := fs.Int("warmup", 3, "warm-up iterations per command")
	csv := fs.Bool("csv", false, "emit CSV instead of a table")
	parallel := fs.Int("parallel", 1, "concurrent workers for measurements (1 = sequential)")
	_ = fs.Parse(args)
	if *bin == "" || *runs < 1 || *warmup < 0 || *parallel < 1 {
		fs.Usage()
		os.Exit(2)
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	commands := []struct {
		name string
		args []string
	}{
		{"events", []string{"events"}},
		{"show", []string{"show", "module.graph"}},
		{"locate", []string{"locate", "internal/graph/graph.go"}},
		{"locate-many", []string{"locate-many", "cmd/agentguard/main.go", "internal/graph/graph.go", "README.md", "go.mod"}},
		{"index", []string{"index"}},
		{"check", []string{"check"}},
		{"graph", []string{"graph", "delivery.verify"}},
		{"refs", []string{"refs"}},
		{"lock", []string{"lock"}},
		{"docs HEAD", []string{"docs", "HEAD"}},
		{"tests HEAD", []string{"tests", "HEAD"}},
	}
	rows := make([]row, 0, len(commands))
	for _, c := range commands {
		samples, err := measure(*bin, dir, c.args, *runs, *warmup, *parallel)
		if err != nil {
			return err
		}
		rows = append(rows, row{name: c.name, ms: format(summarize(samples))})
	}
	printResult("CLI command latency (ms)", rows, *csv, *parallel)
	return nil
}

func runScale(args []string) error {
	fs := flag.NewFlagSet("scale", flag.ExitOnError)
	bin := fs.String("bin", "", "path to a built agentguard binary (required)")
	sizes := fs.String("sizes", "10,50,200", "comma-separated node counts")
	runs := fs.Int("runs", 20, "measured iterations per command")
	warmup := fs.Int("warmup", 2, "warm-up iterations per command")
	csv := fs.Bool("csv", false, "emit CSV instead of a table")
	parallel := fs.Int("parallel", 1, "concurrent workers for measurements (1 = sequential)")
	_ = fs.Parse(args)
	if *bin == "" || *runs < 1 || *warmup < 0 || *parallel < 1 {
		fs.Usage()
		os.Exit(2)
	}
	counts, err := parseSizes(*sizes)
	if err != nil {
		return err
	}
	root, err := os.MkdirTemp("", "agentguard-bench-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	rows := make([]row, 0, len(counts)*3)
	for _, n := range counts {
		dir, err := genGraph(root, n, *bin)
		if err != nil {
			return err
		}
		for _, c := range []struct {
			name string
			args []string
		}{
			{"locate", []string{"locate", "src/file_0.go"}},
			{"index", []string{"index"}},
			{"check", []string{"check"}},
		} {
			samples, err := measure(*bin, dir, c.args, *runs, *warmup, *parallel)
			if err != nil {
				return err
			}
			rows = append(rows, row{name: fmt.Sprintf("%d/%s", n, c.name), ms: format(summarize(samples))})
		}
	}
	printResult("Synthetic graph scaling: nodes/command (ms)", rows, *csv, *parallel)
	return nil
}

func parseSizes(s string) ([]int, error) {
	var out []int
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("invalid size %q", part)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, errors.New("no sizes")
	}
	return out, nil
}

// genGraph writes a valid synthetic governance graph and derives paths.json
// with the binary under test, so the index format stays authoritative.
func genGraph(root string, n int, bin string) (string, error) {
	dir := filepath.Join(root, fmt.Sprintf("n%d", n))
	guard := filepath.Join(dir, ".agentguard")
	if err := os.MkdirAll(filepath.Join(guard, "nodes"), 0o755); err != nil {
		return "", err
	}
	if err := writeJSON(filepath.Join(guard, "events.json"), map[string]string{"bench.verify": "workflow.delivery"}); err != nil {
		return "", err
	}
	// workflow 的 steps 有 32 项上限，固定一步即可；规模由 code 节点数体现。
	steps := map[string]map[string]string{
		"s0": {"business": "business.b0", "pass": "passed", "fail": "blocked"},
	}
	if err := writeJSON(filepath.Join(guard, "nodes", "workflow.delivery.json"), map[string]any{
		"kind": "workflow", "summary": "synthetic delivery workflow",
		"trigger": "bench", "gate": "all steps pass",
		"start": "s0", "steps": steps,
	}); err != nil {
		return "", err
	}
	for i := 0; i < n; i++ {
		if err := writeJSON(filepath.Join(guard, "nodes", fmt.Sprintf("code.c%d.json", i)), map[string]any{
			"kind": "code", "summary": "synthetic code node",
			"entry": "src/file.go", "verify": "noop",
			"paths":   []string{fmt.Sprintf("src/file_%d.go", i)},
			"command": []string{"true"},
		}); err != nil {
			return "", err
		}
		if err := writeJSON(filepath.Join(guard, "nodes", fmt.Sprintf("module.m%d.json", i)), map[string]any{
			"kind": "module", "summary": "synthetic module node",
			"duty": "own one code node", "boundary": "no other nodes",
			"refs": []string{fmt.Sprintf("code.c%d", i)},
		}); err != nil {
			return "", err
		}
		if err := writeJSON(filepath.Join(guard, "nodes", fmt.Sprintf("business.b%d.json", i)), map[string]any{
			"kind": "business", "summary": "synthetic business node",
			"goal": "own one module", "accept": "ref resolves",
			"refs": []string{fmt.Sprintf("module.m%d", i)},
		}); err != nil {
			return "", err
		}
	}
	cmd := exec.Command(bin, "index")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(guard, "paths.json"), out, 0o644); err != nil {
		return "", err
	}
	// 合成图必须通过 check，否则规模基准测的是失败路径。
	verify := exec.Command(bin, "check")
	verify.Dir = dir
	if out, err := verify.CombinedOutput(); err != nil {
		return "", fmt.Errorf("invalid synthetic graph: %w\n%s", err, out)
	}
	return dir, nil
}

func measure(bin, dir string, args []string, runs, warmup, parallel int) ([]time.Duration, error) {
	for i := 0; i < warmup; i++ {
		if err := runOnce(bin, dir, args); err != nil {
			return nil, err
		}
	}
	samples := make([]time.Duration, runs)
	if parallel <= 1 {
		for i := range samples {
			start := time.Now()
			if err := runOnce(bin, dir, args); err != nil {
				return nil, err
			}
			samples[i] = time.Since(start)
		}
		return samples, nil
	}
	errs := make([]error, runs)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(parallel, runs) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				start := time.Now()
				errs[i] = runOnce(bin, dir, args)
				samples[i] = time.Since(start)
			}
		}()
	}
	for i := range samples {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return samples, nil
}

func runOnce(bin, dir string, args []string) error {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if exit.ExitCode() == 2 {
			return fmt.Errorf("%s %v: usage error (exit 2)", bin, args)
		}
		return nil // 业务退出码是评测结果，不影响耗时采集
	}
	return err
}

func summarize(samples []time.Duration) stats {
	s := append([]time.Duration(nil), samples...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	var total time.Duration
	for _, d := range s {
		total += d
	}
	at := func(p float64) time.Duration {
		rank := int(math.Ceil(p * float64(len(s))))
		if rank < 1 {
			rank = 1
		}
		if rank > len(s) {
			rank = len(s)
		}
		return s[rank-1]
	}
	return stats{min: s[0], avg: total / time.Duration(len(s)), p50: at(0.5), p95: at(0.95), max: s[len(s)-1]}
}

func format(s stats) [5]string {
	ms := func(d time.Duration) string {
		return strconv.FormatFloat(float64(d)/float64(time.Millisecond), 'f', 2, 64)
	}
	return [5]string{ms(s.min), ms(s.p50), ms(s.p95), ms(s.max), ms(s.avg)}
}

func printResult(title string, rows []row, csv bool, parallel int) {
	header := []string{"command", "min", "p50", "p95", "max", "avg"}
	if csv {
		fmt.Println(strings.Join(append(header, "parallel"), ","))
		for _, r := range rows {
			fmt.Printf("%s,%s,%d\n", r.name, strings.Join(r.ms[:], ","), parallel)
		}
		return
	}
	if parallel > 1 {
		title = fmt.Sprintf("%s (parallel=%d)", title, parallel)
	}
	fmt.Println(title)
	fmt.Printf("%-12s %10s %10s %10s %10s %10s\n", header[0], header[1], header[2], header[3], header[4], header[5])
	for _, r := range rows {
		fmt.Printf("%-12s %10s %10s %10s %10s %10s\n", r.name, r.ms[0], r.ms[1], r.ms[2], r.ms[3], r.ms[4])
	}
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
