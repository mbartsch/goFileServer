# Agent instructions — ncclone

## Style modes (apply at session start, stay on)
- `/ponytail ultra` — smallest complete change; question any part of a request the need does not justify.
- `/ultracave` — terse caveman replies (payload only). Persisted text (code, comments, docs, commits) stays plain prose.

## Shell
- Always prefix every shell command with `rtk` (e.g. `rtk go test ./...`, `rtk git status`, `rtk gofmt -l .`), including commands run by subagents (put this rule in their brief). Never run a bare command. Re-run as `rtk bypass <cmd>` only when output is empty, garbled or contradicts the exit code.
- Write files with LF line endings. In Python on Windows use `open(p, 'w', newline='\n')`; the default writes CRLF and rewrites the whole file.

## Project
- Read every file in `docs/` at session start. Start with `docs/HANDOVER.md`: current state, remaining steps in order, known gaps. Design: `docs/DESIGN.md`.
- Use graphify for any question about the codebase: if `graphify-out/` exists, query it first (`/graphify query ...`) before grepping; rebuild it (`/graphify . --update`) after large changes.
- Run tests: `go test ./...` (Postgres: set `NCCLONE_TEST_PG`).
- One shared `vfs.Service` instance (its per-storage locks, `vfs/locks.go`, only work as a singleton). All user-facing file operations go through `vfs`, never `files` directly.
- Keep `docs/HANDOVER.md` always up to date: update it after every finished item, every decision and every discovered gap, before moving on, so another agent can take over at any moment (the 5-hour usage window can end without warning).

## Token policy
- Self-contained coding tasks with a precise brief (a new storage backend, a cache implementation, a handler plus tests) go to a cheap agent: `executor` with `model: sonnet`, low effort. Give it exact file names, interfaces, and acceptance tests, and tell it not to touch other files.
- Keep in the main session only what needs cross-package context: wiring, design decisions, review of agent output.
- A fresh agent starts cold: a vague brief costs more than doing the task inline. If the brief would be longer than the change, do it inline.
- Always review an agent's diff and run `go test ./...` before accepting it.
