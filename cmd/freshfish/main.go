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

	"freshfish/internal/graph"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeRootHelp(stderr)
		return 2
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		if len(args) == 1 {
			writeRootHelp(stdout)
			return 0
		}
		if args[0] == "help" && len(args) == 2 {
			if args[1] == "help" {
				writeRootHelp(stdout)
				return 0
			}
			if c, ok := lookupCommand(args[1]); ok {
				writeCommandHelp(stdout, c)
				return 0
			}
		}
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if len(args) == 2 && (args[1] == "-h" || args[1] == "--help") {
		if c, ok := lookupCommand(args[0]); ok {
			writeCommandHelp(stdout, c)
			return 0
		}
	}
	c, ok := lookupCommand(args[0])
	if !ok || !c.accepts(args[1:]) {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	repo, e := os.OpenRoot(".")
	if e != nil {
		fmt.Fprintln(stderr, e)
		return 2
	}
	defer repo.Close()
	dir, e := repo.OpenRoot(".freshfish")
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
		var loc *graph.Locator
		loc, e = graph.NewLocator(i)
		if e != nil {
			break
		}
		match, ok := loc.Locate(args[1])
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
		var loc *graph.Locator
		loc, e = graph.NewLocator(i)
		if e != nil {
			break
		}
		matches := make(map[string]*graph.Match, len(args)-1)
		for _, p := range args[1:] {
			if !graph.RepoPath(p) {
				e = fmt.Errorf("invalid repository-relative path %q", p)
				break
			}
			if m, ok := loc.Locate(p); ok {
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
			e = errors.New("stale paths.json; regenerate with freshfish index")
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
		code = runConfirm(ctx, s, stdout, stderr, args[1:])
	case "verify":
		code = runVerify(ctx, s, stdout, stderr)
	case "trigger":
		// Repository config is validated first: an unknown field such as
		// "allow" must fail even though repository config can never expand
		// the command allowlist.
		if _, e = s.Config(); e != nil {
			break
		}
		allow, allowErr := effectiveAllowlist()
		if allowErr != nil {
			e = allowErr
			break
		}
		var result string
		result, e = s.Trigger(ctx, args[1], func(runCtx context.Context, spec graph.RunSpec) (bool, error) {
			argv := spec.Argv
			if len(argv) == 0 || !allow[argv[0]] {
				return false, fmt.Errorf("command not allowed: %v", argv)
			}
			var cancel context.CancelFunc
			if spec.Timeout > 0 {
				runCtx, cancel = context.WithTimeout(runCtx, spec.Timeout)
				defer cancel()
			}
			cmd := exec.CommandContext(runCtx, argv[0], argv[1:]...)
			cmd.Dir = spec.Dir
			cmd.Stdout, cmd.Stderr = stderr, stderr
			runErr := cmd.Run()
			// A step deadline is a failed step (the fail edge), not an
			// execution error. The outer signal context takes precedence.
			if runCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
				fmt.Fprintf(stderr, "step %s: timeout\n", spec.Step)
				return false, nil
			}
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) {
				// A negative exit code means the process was terminated by a
				// signal; a normal nonzero exit is a failed step.
				if exitErr.ExitCode() < 0 {
					return false, runErr
				}
				return false, nil
			}
			if runErr != nil {
				// Executable missing, dir missing, or another start failure.
				return false, runErr
			}
			return true, nil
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
