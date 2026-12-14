package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"agentguard/internal/guard"
	"agentguard/internal/route"
)

const usage = "usage: agentguard route <repo-relative-path> | agentguard check [go-package-pattern ...]"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(stdout, usage)
		return 0
	case "route":
		if len(args) != 2 {
			break
		}
		docs, err := route.Load(".", args[1])
		if err != nil {
			fmt.Fprintln(stderr, err)
			if errors.Is(err, route.ErrNoMatch) {
				return 1
			}
			return 2
		}
		for _, doc := range docs {
			if _, err := fmt.Fprintf(stdout, "## %s\n\n%s\n\n", doc.Path, strings.TrimRight(doc.Content, "\r\n")); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
		}
		return 0
	case "check":
		diagnostics, err := guard.Check(".", args[1:]...)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		for _, d := range diagnostics {
			fmt.Fprintf(stderr, "%s: %s: do not compile a regexp in a package-level variable initializer\n", d.Pos, d.Rule)
		}
		if len(diagnostics) > 0 {
			return 1
		}
		return 0
	}
	fmt.Fprintln(stderr, usage)
	return 2
}
