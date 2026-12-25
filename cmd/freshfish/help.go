package main

import (
	"fmt"
	"io"
)

// command describes one subcommand: its arguments, arity, and built-in help.
type command struct {
	name     string
	args     string
	nargs    int
	variadic bool
	summary  string
	detail   string
}

var commands = []command{
	{name: "events", summary: "List events and the workflow each one triggers.",
		detail: "Print a JSON object mapping each event name to the workflow it triggers."},
	{name: "show", args: "<node-id>", nargs: 1, summary: "Print one graph node.",
		detail: "Print one graph node as JSON, including its knowledge fields and refs. Follow refs to walk the graph one node at a time instead of reading the whole node directory."},
	{name: "locate", args: "<path>", nargs: 1, summary: "Find the owners of a repository-relative path.",
		detail: "Print the code node, module, and businesses that own a repository-relative path as JSON. Exact files win, then the longest directory prefix, then globs ordered by literal specificity. Exit status 1 means no node owns the path."},
	{name: "locate-many", args: "<path>...", nargs: 1, variadic: true, summary: "Locate several paths in one pass.",
		detail: "Locate one or more repository-relative paths in a single pass. Print a JSON object keyed by path; a path with no owner maps to null. An invalid path exits 2."},
	{name: "index", summary: "Generate the path index from node declarations.",
		detail: "Print the path index generated from node declarations, usually redirected to .freshfish/paths.json. The index is derived output and must not be edited by hand."},
	{name: "check", summary: "Validate the graph and its path index.",
		detail: "Validate the graph declarations and verify that .freshfish/paths.json matches them. Exit status 2 means the graph is invalid or the index is stale."},
	{name: "graph", args: "<event>", nargs: 1, summary: "Print the Mermaid diagram for an event.",
		detail: "Print the stored Mermaid diagram for an event's workflow."},
	{name: "trigger", args: "<event>", nargs: 1, summary: "Run an event's workflow and report its result.",
		detail: "Run the commands declared by an event's workflow and print its terminal state as JSON. Each step executes its code's command directly without a shell; argv[0] must be an allowlisted bare executable name. The allowlist is the built-in set {go, true, false}, the user config file freshfish/config.json (field \"allow\"), and the comma-separated FRESHFISH_ALLOW environment variable; repository config cannot add commands. A code node's optional dir sets the working directory and timeout bounds the step duration: a timeout or nonzero exit follows the fail edge and blocks the workflow, while an unallowed command, missing executable, invalid or missing dir, and external cancellation exit 2. Exit status 0 means passed, 1 means blocked, and 2 means a configuration or command error."},
	{name: "docs", args: "<base|--staged|--auto>", nargs: 1, summary: "Show the docs to review for a change set.",
		detail: "Show the documentation to review for changes since git merge-base <base> HEAD, or in the staged index with --staged. Classification puts bound docs first, bound tests second, then owned source files; direct source changes propagate to dependents as impactedBy. With --auto the base is resolved in order: FRESHFISH_BASE (blank or whitespace-only is unset), the current branch upstream @{upstream}, then config.baseRef; if none is available the command exits 2. Print the review report as JSON and a reminder on stderr; exit status 1 means the review is not confirmed. Run freshfish confirm <code>... for each reviewed code."},
	{name: "tests", args: "<base|--staged|--auto>", nargs: 1, summary: "Show the tests to review for a change set.",
		detail: "Show the bound tests to review for changes since git merge-base <base> HEAD, or in the staged index with --staged. Classification puts bound docs first, bound tests second, then owned source files; direct source changes propagate to dependents as impactedBy. With --auto the base is resolved in order: FRESHFISH_BASE (blank or whitespace-only is unset), the current branch upstream @{upstream}, then config.baseRef; if none is available the command exits 2. Print the review report as JSON and a reminder on stderr; exit status 1 means the review is not confirmed. It does not require test files to change; run freshfish confirm <code>... for each reviewed code."},
	{name: "refs", summary: "Validate documented paths, Markdown links and doc bindings.",
		detail: "Check that paths declared in docs and tests exist, Markdown links resolve, repository files have an owner, and every Markdown document is bound to a code node's docs. Markdown scanning skips fenced blocks and inline code; config ignore narrows the scan, and site-root links resolve under docsSiteRoot when configured. Print the report as JSON; exit status 1 means issues remain."},
	{name: "confirm", args: "<code>...", nargs: 1, variadic: true, summary: "Record the current state for each named code.",
		detail: "For each code ID, compute the digest of its owned files, dependency closure, and own bound docs/tests, and atomically write .freshfish/confirmations/<code>.json. Requires a Git repository. Codes must be existing code nodes; no arguments is a usage error."},
	{name: "verify", summary: "Verify per-code confirmation records.",
		detail: "Check every code with a bound doc or test against .freshfish/confirmations/<code>.json. Exit status 1 means a record is missing or its digest changed; a corrupt record exits 2. Run freshfish confirm <code> to renew a record."},
}

func (c command) synopsis() string {
	if c.args == "" {
		return c.name
	}
	return c.name + " " + c.args
}

func (c command) accepts(args []string) bool {
	if c.variadic {
		return len(args) >= c.nargs
	}
	return len(args) == c.nargs
}

func lookupCommand(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

const usage = "usage: freshfish <command> [arguments]"

const helpHeader = `Freshfish is a repository governance map and delivery gate.

It records who owns each path, which docs go with which code, and what to run
before delivery.

usage:
  freshfish <command> [arguments]
  freshfish help [command]
  freshfish -h | --help

commands:
`

const helpFooter = `
arguments:
  <base>     Git ref to compare against. The change set starts at
             git merge-base <base> HEAD and includes untracked files.
  --staged   Read the staged index instead of the working tree.
  --auto     Resolve the base from FRESHFISH_BASE, the branch upstream,
             then config.baseRef; see freshfish help docs.

exit status:
  0  success, including a passed workflow
  1  no owner, review not confirmed, confirmation check failed, or workflow blocked
  2  usage error, invalid graph, stale index, or command execution error

examples:
  freshfish locate cmd/freshfish/main.go
  freshfish show module.cli
  freshfish docs --staged
  freshfish trigger delivery.verify

Run "freshfish help <command>" for details on one command.
`

func writeRootHelp(w io.Writer) {
	width := 0
	for _, c := range commands {
		width = max(width, len(c.synopsis()))
	}
	fmt.Fprint(w, helpHeader)
	for _, c := range commands {
		fmt.Fprintf(w, "  %-*s  %s\n", width, c.synopsis(), c.summary)
	}
	fmt.Fprint(w, helpFooter)
}

func writeCommandHelp(w io.Writer, c command) {
	fmt.Fprintf(w, "usage:\n  freshfish %s\n\n%s\n\nRun \"freshfish help\" to see all commands.\n", c.synopsis(), c.detail)
}
