package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"reflect"
	"syscall"

	"agentguard/internal/graph"
)

const usage = `usage: agentguard events | show <id> | locate <path> | locate-many <path>... | index | check | graph <event> | trigger <event> | docs <base|--staged> | tests <base|--staged> | refs | confirm | lock`

var arity = map[string]int{"events": 1, "show": 2, "locate": 2, "index": 1, "check": 1, "graph": 2, "trigger": 2, "docs": 2, "tests": 2, "refs": 1, "confirm": 1, "lock": 1}

// allowedCommands is the allowlist of executables trigger may spawn from graph metadata.
var allowedCommands = map[string]bool{"go": true, "true": true, "false": true}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	// locate-many 是变参命令：一次加载索引，解析多个路径。
	if args[0] == "locate-many" {
		if len(args) < 2 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
	} else if arity[args[0]] != len(args) {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	repo, e := os.OpenRoot(".")
	if e != nil {
		fmt.Fprintln(stderr, e)
		return 2
	}
	defer repo.Close()
	dir, e := repo.OpenRoot(".agentguard")
	if e != nil {
		fmt.Fprintln(stderr, e)
		return 2
	}
	defer dir.Close()
	s := graph.Store{FS: dir.FS()}
	out := json.NewEncoder(stdout)
	code := 0
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch args[0] {
	case "events":
		var events map[string]string
		events, e = s.Events()
		if e == nil {
			e = out.Encode(events)
		}
	case "show":
		var n graph.Node
		n, e = s.Node(args[1])
		if e == nil {
			e = out.Encode(n)
		}
	case "locate":
		if !graph.RepoPath(args[1]) {
			e = fmt.Errorf("invalid repository-relative path %q", args[1])
			break
		}
		var i graph.Index
		i, e = s.Index()
		if e != nil {
			break
		}
		match, ok := i.Locate(args[1])
		if !ok {
			fmt.Fprintf(stderr, "no graph owner for %q\n", args[1])
			return 1
		}
		e = out.Encode(match)
	case "locate-many":
		var i graph.Index
		i, e = s.Index()
		if e != nil {
			break
		}
		matches := make(map[string]*graph.Match, len(args)-1)
		for _, p := range args[1:] {
			if !graph.RepoPath(p) {
				e = fmt.Errorf("invalid repository-relative path %q", p)
				break
			}
			if m, ok := i.Locate(p); ok {
				match := m
				matches[p] = &match
			} else {
				matches[p] = nil
			}
		}
		if e == nil {
			e = out.Encode(matches)
		}
	case "index", "check":
		var expected graph.Index
		expected, e = s.Build()
		if e != nil {
			break
		}
		if args[0] == "index" {
			out.SetIndent("", "  ")
			e = out.Encode(expected)
			break
		}
		var actual graph.Index
		actual, e = s.Index()
		if e != nil {
			break
		}
		if !reflect.DeepEqual(actual, expected) {
			e = errors.New("stale paths.json; regenerate with agentguard index")
		}
	case "graph":
		var text string
		text, e = s.Mermaid(args[1])
		if e == nil {
			_, e = io.WriteString(stdout, text)
		}
	case "docs":
		code = runDocs(ctx, s, stdout, stderr, args[1])
	case "tests":
		code = runTests(ctx, s, stdout, stderr, args[1])
	case "refs":
		code = runRefs(ctx, s, stdout, stderr)
	case "confirm":
		code = runConfirm(ctx, s, stdout, stderr)
	case "lock":
		code = runLock(ctx, s, stdout, stderr)
	case "trigger":
		var result string
		result, e = s.Trigger(ctx, args[1], func(ctx context.Context, argv []string) (bool, error) {
			if len(argv) == 0 || !allowedCommands[argv[0]] {
				return false, fmt.Errorf("command not allowed: %v", argv)
			}
			cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
			cmd.Stdout, cmd.Stderr = stderr, stderr
			err := cmd.Run()
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			var failed *exec.ExitError
			if errors.As(err, &failed) {
				if failed.ExitCode() < 0 {
					return false, err
				}
				return false, nil
			}
			return err == nil, err
		})
		if e == nil {
			e = out.Encode(result)
			if result == "blocked" {
				code = 1
			}
		}
	}
	if e != nil {
		fmt.Fprintln(stderr, e)
		return 2
	}
	return code
}
