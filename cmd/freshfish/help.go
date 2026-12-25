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
		detail: "Print the code node, module, and businesses that own a repository-relative path as JSON. An exact file match wins; otherwise the deepest directory prefix does. Exit status 1 means no node owns the path."},
	{name: "locate-many", args: "<path>...", nargs: 1, variadic: true, summary: "Locate several paths in one pass.",
		detail: "Locate one or more repository-relative paths in a single pass. Print a JSON object keyed by path; a path with no owner maps to null. An invalid path exits 2."},
	{name: "index", summary: "Generate the path index from node declarations.",
		detail: "Print the path index generated from node declarations, usually redirected to .freshfish/paths.json. The index is derived output and must not be edited by hand."},
	{name: "check", summary: "Validate the graph and its path index.",
		detail: "Validate the graph declarations and verify that .freshfish/paths.json matches them. Exit status 2 means the graph is invalid or the index is stale."},
	{name: "graph", args: "<event>", nargs: 1, summary: "Print the Mermaid diagram for an event.",
		detail: "Print the stored Mermaid diagram for an event's workflow."},
	{name: "trigger", args: "<event>", nargs: 1, summary: "Run an event's workflow and report its result.",
		detail: "Run the commands declared by an event's workflow and print its terminal state as JSON. Exit status 0 means passed, 1 means blocked, and 2 means a configuration or command error."},
	{name: "docs", args: "<base|--staged>", nargs: 1, summary: "Show the docs to review for a change set.",
		detail: "Show the documentation to review for code changed since git merge-base <base> HEAD, or in the staged index with --staged. Print the review report as JSON and a reminder on stderr; exit status 1 means the review is not confirmed. Run freshfish confirm once reviewed."},
	{name: "tests", args: "<base|--staged>", nargs: 1, summary: "Require test updates for code changes.",
		detail: "Check that code changed since git merge-base <base> HEAD, or in the staged index with --staged, also updates each code node's bound tests. Exit status 1 means a bound test is missing from the change set."},
	{name: "refs", summary: "Validate documented paths and Markdown links.",
		detail: "Check that paths declared in docs exist, Markdown links resolve, and repository files have an owner. Print the report as JSON; exit status 1 means issues remain."},
	{name: "confirm", summary: "Record that the current docs review is complete.",
		detail: "Record the current docs review in .freshfish/docs.lock.json for the current change set. Requires a Git repository."},
	{name: "lock", summary: "Verify the docs review record.",
		detail: "Verify .freshfish/docs.lock.json against the current change set and state. Exit status 1 means the record is missing, stale, or does not match."},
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

exit status:
  0  success, including a passed workflow
  1  no owner, review or tests required, doc or lock check failed, or workflow blocked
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
