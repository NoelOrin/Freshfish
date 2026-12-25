# Freshfish

<p align="center">
  <img src="app/docs/public/freshfish-logo.svg" alt="Freshfish" width="110">
</p>

<p align="center">
  A small CLI that answers three questions about a repo: <i>Who owns this file? Which docs should I re-check after a code change? Did all the pre-delivery checks pass?</i>
</p>

<p align="center">
  <a href="README.zh-CN.md">中文</a> · 
  <a href="https://noelorin.github.io/Freshfish/">Docs</a> · 
  <a href="https://www.npmjs.com/package/freshfish">npm</a> · 
  <a href="https://github.com/NoelOrin/Freshfish/releases">Releases</a> · 
  <a href="https://github.com/NoelOrin/Freshfish/issues">Issues</a>
</p>

<p align="center">
  <a href="https://github.com/NoelOrin/Freshfish/actions/workflows/build.yml"><img src="https://github.com/NoelOrin/Freshfish/actions/workflows/build.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/NoelOrin/Freshfish/actions/workflows/docs.yml"><img src="https://github.com/NoelOrin/Freshfish/actions/workflows/docs.yml/badge.svg" alt="Docs"></a>
  <a href="https://www.npmjs.com/package/freshfish"><img src="https://img.shields.io/npm/v/freshfish" alt="npm version"></a>
  <img src="https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go" alt="Go 1.24+">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="MIT license"></a>
</p>

## Contents

- [What it does](#what-it-does)
- [Features](#features)
- [Install](#install)
- [Quick start](#quick-start)
- [A day in the life](#a-day-in-the-life)
- [How it works](#how-it-works)
- [For AI agents](#for-ai-agents)
- [Go deeper](#go-deeper)
- [Node knowledge](#node-knowledge)
- [Safety and robustness](#safety-and-robustness)
- [Branching](#branching)
- [Releases](#releases)
- [Contributing](#contributing)
- [License](#license)

## What it does

In a repo worked on by people and AI agents, three things tend to get lost: who is responsible for a file, which docs went stale when code changed, and whether the final checks actually ran. Freshfish writes those answers into a small set of files inside the repo (`.freshfish/`) and gives you one `freshfish` command to ask them. Think of it as **a map plus a checklist**: the map says who owns what, the checklist says what has to be true before you ship.

It is **not** an AI agent. It does not read your docs for you, score "doc rot", scan source code or ASTs, install Git hooks, or call any external service.

## Features

- **Ownership on demand** — point at any file (even a brand-new one) and get its module, responsibility, and boundaries.
- **Docs and tests review reminders** — on code changes, hands the related docs, bound tests, dependency-impacted codes and their owners to you or your agent, and asks for a per-code confirmation.
- **Checks that fit together** — docs/tests review gates with `changedFiles`/`changedDocs`/`changedTests`/`impactedBy`, doc links, unbound-doc detection, per-code confirmation records with `verify`, and the full delivery gate all read the same map.
- **Ready for AI agents** — ships a skill that teaches agents to ask the map first instead of dumping the whole repo into context.
- **Small and self-contained** — one Go binary, no server, no Git hook installation, no source/AST scanning, no doc-quality scoring.
- **Cross-platform** — prebuilt binaries for Linux, macOS, Windows on amd64 and arm64, published to npm and GitHub Releases.

## Install

Easiest way — the npm package already includes the prebuilt binaries, so you don't need Go:

```sh
npm install -g freshfish
freshfish --help
```

Or download a binary directly from [GitHub Releases](https://github.com/NoelOrin/Freshfish/releases). Working on this repo itself (Go 1.24+)? Use `go run ./cmd/freshfish` or build locally:

```sh
go build -o ~/bin/freshfish ./cmd/freshfish
```

## Quick start

Run these from the repo root. Each command reads only the small piece it needs — it never dumps the whole map or scans your source code.

```sh
freshfish locate cmd/freshfish/docs.go   # who owns this file?
freshfish show module.docs               # explain this one piece
freshfish docs --auto                    # which docs need a look? (CI/push baseline)
freshfish trigger delivery.verify        # run the full checklist
```

For example, `locate cmd/freshfish/docs.go` prints one line of JSON: `code.docs`, its module `module.docs`, and the flows that use it. You only need to remember three things: **locate tells you where to look, show reads one entry at a time, trigger runs the checks**. For many paths at once, use `locate-many <path>...`.

`docs` and `tests` accept `<base>`, `--staged`, or `--auto`. With `--auto` the baseline is resolved as `FRESHFISH_BASE` (blank or whitespace-only is unset), then the current branch upstream `@{upstream}`, then `config.baseRef`; if none resolves, the command exits 2. The JSON `base` field reports the actual resolved baseline.

For the full command list, exit statuses, and examples, run `freshfish help`. Use `freshfish help <command>` (or `freshfish <command> --help`) for one command in detail.

## A day in the life

1. You change some code.
2. Run `freshfish docs HEAD` (or `freshfish docs --staged` before committing, `freshfish docs --auto` in CI or on a push). It prints the docs tied to that code, who owns them, and what the module is responsible for.
3. Open those docs and decide: update them if they no longer match, leave them alone if they don't need changes. Run `freshfish tests HEAD` for the same kind of reminder for bound tests: it only tells you what to review and never requires test files to change. Then confirm the reviewed codes by name, e.g. `freshfish confirm code.docs code.docs-tests`. Each code gets its own record; one record covers both that code's bound docs and bound tests, and its digest also covers the owned files of every code in its `dependsOn` closure.
4. Before delivery, run `freshfish trigger delivery.verify`. It validates the graph, runs the docs/tests gates, checks doc links and that every Markdown doc is bound, runs `verify` over the per-code confirmation records, and then runs Go tests.

The key point: **it does not force you to edit docs or tests — it just makes sure you don't forget to look.** If you changed code, commit the updated confirmation files (`.freshfish/confirmations/<code>.json`) for the codes you reviewed with it; otherwise the `verify` step and the CI gates stop you. `verify` is read-only: it checks every code with a bound doc or test and never writes records.

### Change classification and dependency impact

Each changed file is classified by priority: a path bound in some code's `docs` is a `changedDocs` entry; otherwise a path bound in some code's `tests` is a `changedTests` entry; otherwise a path owned by a code is a direct `changedFiles` entry. There is no special `*_test.go` rule: an owned but unbound test file is a direct source change. Binding changes do not propagate; only direct source changes seed dependency propagation. If B `dependsOn` A, a source change in A lists A in B's `impactedBy`, and the docs/tests gates for B then require confirmation.

### Configuration

`.freshfish/config.json` is optional and strictly decoded (unknown fields are rejected):

- `docsSiteRoot` (a repo-relative path, e.g. `"app/docs"`): resolves site-root Markdown links such as `/guide/hooks` under that directory, appending `.md` when the link has no extension. Without it, site-root links are skipped as non-repo links.
- `baseRef`: the final `--auto` fallback baseline.
- `ignore` (up to 128 glob patterns): narrows only `refs` scanning of `unowned`, `unbound`, and Markdown links. It does not affect docs/tests declaration existence checks, path ownership, or confirmation digests.

`refs` skips Markdown fenced code blocks (```` ``` ```` and `~~~`) and inline code spans when scanning links, so examples in code are not treated as links.

## How it works

Everything lives in `.freshfish/` right next to the code, so it is versioned with the repo and needs no server. The four layers are just a chain of questions: an **event** ("deliver this") points to **steps**, each step names the **code** it runs, and each code covers the files it owns plus the docs and tests that go with it. A module may own many codes (`module.refs` is a 1–128 list), and a workflow step explicitly selects one of the codes owned by its business's module. `freshfish check` validates the whole map without running anything.

Code ownership paths support literal files, directory prefixes ending in `/`, and globs (`*`, `?`, `**`, `**/`); the most specific match wins (exact file, then the longest directory prefix, then the glob with the most literal characters). `code.dependsOn` declares dependencies: if B depends on A, changes in A propagate to B's review scope and confirmation digest.

JSON definitions are the only files you edit. `.freshfish/paths.json` (path index), `.freshfish/delivery.verify.mmd` (diagram), and `.freshfish/confirmations/<code>.json` (per-code records written by `confirm`) are generated or machine-written — never hand-edit the index or diagram. If a module's job changes, update that module's note in `.freshfish/nodes/` along with the code.

## For AI agents

[skills/freshfish/SKILL.md](skills/freshfish/SKILL.md) is a ready-made skill for external agents: spot `.freshfish/`, look up ownership with `locate`, read one node at a time with `show`, and run `trigger` before finishing. Link it into your runtime's skill directory:

```sh
ln -s "$PWD/skills/freshfish" ~/.dsh/skills/freshfish   # adjust for your runtime
```

## Go deeper

- [All commands](app/docs/guide/commands.md)
- [Docs review gate](app/docs/guide/doc-gate.md)
- [Four-layer model](app/docs/guide/governance.md)
- [Optional Git hooks](app/docs/guide/hooks.md)
- [Docs site source](app/docs/README.md) · [Docs site](https://noelorin.github.io/Freshfish/)
- [Benchmarks](eval/README.md)

The [docs site](https://noelorin.github.io/Freshfish/) is rebuilt and deployed when a release tag `vX.Y.Z` is pushed; RC tags do not update it.

## Node knowledge

Every node has to say two things: how it connects to other nodes, and what someone working on it must know. The "knowledge" fields below are required — `check` and `show` reject a node that is missing them. `summary` is the one-line takeaway shown by `locate` / `graph` / `trigger`; `body` is optional for longer notes.

| Layer | What it must state |
|---|---|
| `workflow` | When to run, and what pass / block means · `trigger`, `gate` |
| `business` | What this check is for, and how to know it succeeded · `goal`, `accept` |
| `module` | What it owns, and what it must not touch · `duty`, `boundary` |
| `code` | Where to start reading, and what the check decides · `entry`, `verify` |
| `doc` | Who owns the doc, and when to re-check it · `owner`, `review` |

Structural limits (validated by `check`): each list accepts up to 128 entries (`refs`, `steps`, `paths`, `docs`, `tests`, `dependsOn`, `command`); `tools` up to 64; `summary` ≤ 2048 bytes; knowledge fields ≤ 4096 bytes; `body` ≤ 16384 bytes; a tool hint ≤ 256 bytes; node and config files ≤ 65536 bytes. Every `code` node must explicitly contain both a `docs` and a `tests` JSON key (an empty array is a valid declaration of "none"); `paths` is required and a `command` may be omitted unless a workflow step references the code. Optional code fields are `dependsOn`, `dir` (a repo-relative working directory), and `timeout` (a positive Go duration such as `2m`). A `module` owns 1–128 codes, each code has exactly one owning module, and a workflow step's `code` must be a command-bearing code owned by the step's business module.

## Safety and robustness

These rules are enforced by code; anyone changing the implementation should keep them:

- Markdown links are resolved only inside the repo; path traversal, absolute paths, and cross-repo links are refused. Site-root links (`/...`) are checked only when `docsSiteRoot` is configured, and code fences/inline code are skipped during link scanning. `ignore` patterns only narrow `refs` scanning, never declaration existence, ownership, or digests.
- Each per-code confirmation record (`.freshfish/confirmations/<code>.json`) is written atomically (temp file, fsync, rename). Its digest covers the code's owned files, its transitive `dependsOn` closure, and its own bound docs/tests; any covered change invalidates it. Confirmation files are excluded from change sets and from digests so confirming never moves the gate. `verify` is read-only and exits 1 for a missing record or digest mismatch, 2 for a corrupt record.
- `trigger` executes each workflow step's code `command` directly without a shell. The effective allowlist is the built-in set `{go, true, false}` union the user config file (`os.UserConfigDir()/freshfish/config.json`, field `allow`) and the comma-separated `FRESHFISH_ALLOW` environment variable; repository config (including `.freshfish/config.json`) can never add commands. A timeout is a failed step (`step <id>: timeout`, blocked, exit 1); an unauthorized command, missing executable, invalid/missing `dir`, or external cancellation exits 2.
- All Git calls go through one isolated boundary, so repo hooks and config can't interfere with read-only checks; pure map commands don't call Git at all.
- Untrusted PRs in CI never run the delivery gate; PR docs/tests gates pass an explicit `BASE_SHA` via `env`. For push/tag delivery runs, CI exports `FRESHFISH_BASE` from `github.event.before` only when it is non-empty and not 40 zeros; otherwise it is unset and `--auto` falls back to upstream or `baseRef`.
- The launcher forwards Ctrl-C / termination signals to the child and preserves the exit status.

Implementation: `cmd/freshfish/refs.go`, `cmd/freshfish/confirm.go`, `cmd/freshfish/allow.go`, `cmd/freshfish/markdown.go`, `cmd/freshfish/sync.go`, `cmd/freshfish/main.go`, `cmd/freshfish/gitcontext.go`, `internal/graph/graph.go`, `internal/graph/pattern.go`, `internal/graph/config.go`, `bin/freshfish.js`.

## Branching

Three levels, longest-lived first. `release` is the only permanent trunk — there is no `main`.

| Branch | Lifetime | Purpose |
|---|---|---|
| `release` | Fixed, long-lived | Always releasable; takes merges from `dev-MMDD` and small `feature/*`, no direct commits. |
| `dev-MMDD` (e.g. `dev-1215`) | One to several weeks | Stage integration branch carrying several `feature/*`; merged back to `release` and deleted when the stage ends. |
| `feature/*` (e.g. `feature/docs-gate`) | 1–2 days | One-change branch off `dev-MMDD` or `release`; deleted after merge. |

Flow: `feature/* → dev-MMDD → release → tag vX.Y.Z[-rc.N] → Release`. Small `feature/*` changes can go straight to `release`. `release` is the protected default branch.

## Releases

Tag `vX.Y.Z` or `vX.Y.Z-rc.N` on `release` to trigger CI: it assembles and publishes the npm package and uploads binaries to GitHub Releases. The version must match [package.json](package.json) (see [scripts/release-meta.js](scripts/release-meta.js)). Stable versions go to npm `latest`; RCs go to the `rc` tag (`npm install freshfish@rc`) and are marked as GitHub prereleases.

## Contributing

Issues and pull requests are welcome. Before opening a PR, read [AGENTS.md](AGENTS.md) and run the same checks CI runs:

```sh
freshfish docs --staged
freshfish tests --staged
freshfish refs
freshfish confirm <code>...   # name every code whose docs/tests you reviewed
freshfish verify
freshfish trigger delivery.verify
```

If you touch code bound to docs, update those docs (or confirm they don't need changes) and include the corresponding `.freshfish/confirmations/<code>.json` records in the PR. New Markdown docs must be owned and bound to some code node's `docs`; otherwise `freshfish refs` lists them as `unowned` / `unbound`. See [Branching](#branching) for where to branch from.

Local Git hooks are managed with [lefthook](https://lefthook.dev/). Run `lefthook install` after cloning (or run `npm install`, which installs them through the `prepare` script). The hooks only trigger the CLI; the agent decides the strategy. `pre-commit` runs `freshfish docs --staged`, `freshfish tests --staged` and `freshfish refs`; `pre-push` runs `freshfish trigger delivery.verify`. The hooks call the gates through `go run ./cmd/freshfish`.

## License

MIT — see [LICENSE](LICENSE).
