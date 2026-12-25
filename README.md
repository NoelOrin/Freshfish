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
- **Docs review reminders** — on code changes, hands the related docs and their owners to you or your agent, and asks for a confirmation.
- **Checks that fit together** — test sync, doc links, confirmation record, and the full delivery gate all read the same map.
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
freshfish docs HEAD                      # which docs need a look?
freshfish trigger delivery.verify        # run the full checklist
```

For example, `locate cmd/freshfish/docs.go` prints one line of JSON: `code.docs`, its module `module.docs`, and the flows that use it. You only need to remember three things: **locate tells you where to look, show reads one entry at a time, trigger runs the checks**. For many paths at once, use `locate-many <path>...`.

For the full command list, exit statuses, and examples, run `freshfish help`. Use `freshfish help <command>` (or `freshfish <command> --help`) for one command in detail.

## A day in the life

1. You change some code.
2. Run `freshfish docs HEAD` (or `freshfish docs --staged` before committing). It prints the docs tied to that code, who owns them, and what the module is responsible for.
3. Open those docs and decide: update them if they no longer match, leave them alone if they don't need changes. Then run `freshfish confirm` to say "checked".
4. Before delivery, run `freshfish trigger delivery.verify`. It checks the map, reminds about docs, checks that tests were updated alongside code, checks doc links and the confirmation record, then runs Go tests.

The key point: **it does not force you to edit docs — it just makes sure you don't forget to look.** If you changed code, commit the updated confirmation file (`.freshfish/docs.lock.json`) with it, otherwise the check in CI will stop you.

## How it works

Everything lives in `.freshfish/` right next to the code, so it is versioned with the repo and needs no server. The four layers are just a chain of questions: an **event** ("deliver this") points to **steps**, each step is a **check**, and each check points to the **code** it covers plus the docs and tests that go with it. `freshfish check` validates the whole map without running anything.

JSON definitions are the only files you edit. `.freshfish/paths.json` (path index) and `.freshfish/delivery.verify.mmd` (diagram) are generated from them — never edit by hand. If a module's job changes, update that module's note in `.freshfish/nodes/` along with the code.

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

## Safety and robustness

These rules are enforced by code; anyone changing the implementation should keep them:

- Links in docs are checked against the repo; path traversal, absolute paths, and cross-repo links are refused.
- The "I checked" record is written atomically, and any change to the files it covers invalidates it.
- `trigger` only runs a short allowlist of commands, never through a shell, and only on trusted repos.
- All Git calls go through one isolated boundary, so repo hooks and config can't interfere with read-only checks; pure map commands don't call Git at all.
- Untrusted PRs in CI never run the delivery gate; the base branch name is passed safely via `env`.
- The launcher forwards Ctrl-C / termination signals to the child and preserves the exit status.

Implementation: `cmd/freshfish/refs.go`, `cmd/freshfish/lock.go`, `cmd/freshfish/main.go`, `cmd/freshfish/gitcontext.go`, `internal/graph/graph.go`, `bin/freshfish.js`.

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
freshfish trigger delivery.verify
```

If you touch code that is bound to docs, update those docs (or confirm they don't need changes) and include `.freshfish/docs.lock.json` in the PR. See [Branching](#branching) for where to branch from.

Local Git hooks are managed with [lefthook](https://lefthook.dev/). Run `lefthook install` after cloning (or run `npm install`, which installs them through the `prepare` script). `pre-commit` runs `freshfish docs --staged` and `freshfish tests --staged`; `pre-push` runs `freshfish trigger delivery.verify`. The hooks call the gates through `go run ./cmd/freshfish`.

## License

MIT — see [LICENSE](LICENSE).
