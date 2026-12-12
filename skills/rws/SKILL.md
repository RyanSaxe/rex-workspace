---
name: rws
description: Create, inspect, message, and clean up coding-agent worktrees across local and remote Rex hosts using `rws`. Use when isolating feature work in a git worktree, spawning parallel or remote-server agents, checking agent status across Rex hosts, sending follow-up instructions to a running agent, or cleaning up finished worktrees.
---

# Rex Workspace (`rws`)

`rws` manages git worktrees, Rex sessions and tabs, and cross-host coding
agents without leaving Rex.

## When to use a worktree

- Create a worktree before editing whenever work should be isolated from the
  main checkout or run in parallel with another agent.
- Never create a worktree inside another worktree.
- Target a remote Rex server with `--host LABEL` (from `rex hosts`) when the
  work needs remote compute, Linux tooling, or a separate machine.

## Start a local or remote worktree agent

```sh
# Local worktree
rws new fix-auth --agent claude --prompt "Fix token refresh on 401 and add tests"

# Remote Rex server (caches clone in ~/.local/share/rws/repos/<owner>/<repo>)
rws new bench-gpu --host linux-box --sync ignored --agent codex --prompt "Profile batch loader"

# Check out a GitHub pull request into ~/worktrees/<repo>/pr-123
rws pr 123 --prompt "Review and reproduce the test failure"
```

- `NAME` becomes both the branch and folder name; use a single kebab-case
  segment (no `/` or spaces).
- Pass `--base origin/main` after fetching when branching from an updated base.
- Pass `--sync none|ignored|dirty` with `--host` to control what local files
  transfer to the remote worktree (`ignored` is the default; `dirty` also ships
  uncommitted tracked and untracked files).
- Pass `--tab` or `--session` to override `open_as` from `config.toml`.
- Pass agent-specific flags after `--` (for example,
  `rws new fix-auth -- --effort high`).
- Write a complete `--prompt`: goal, files to read, out-of-scope boundaries,
  and how to verify. The spawned agent sees nothing of your conversation.
- When run with non-TTY stdout (such as from an agent), `rws new` and `rws pr`
  open the tab or session in the background without switching the user's active
  view.

## Discover and message agents across hosts

```sh
# List worktrees and agent states (pass --host LABEL or --all for remote hosts)
rws ls --all --json

# List active coding agents across hosts with status and block IDs
rws agents --all --json

# Send a follow-up message immediately, or wait until the agent is idle/done
rws send dotfiles/fix-auth "Run the Linux eval check before opening the PR"
rws send linux-box:dotfiles/bench-gpu "Report p95 latency" --wait-idle --timeout 5m
```

- `TARGET` accepts a place label (`PROJECT/NAME`), a host-qualified label
  (`HOST:PROJECT/NAME` or `local:PROJECT/NAME`), `HOST:SESSION_ID/BLOCK_ID`, or
  an exact Rex `block_id`. Omitting a host prefix searches local and all
  configured hosts.
- Place-label lookup matches panes reporting Rex OSC 7501 `program_status`;
  pass an exact `block_id` to send to any other terminal pane.
- `rws send` submits immediately by default; pass `--wait-idle` (with optional
  `--timeout`, default `5m`) to wait until the target reports `idle`, `done`,
  `blocked`, or `error`.
- Only message another agent when coordinating work the user asked to split.
- Run one-off commands in a place's tab with `rws tab DIR -- COMMAND [ARGS...]`.

## Clean up

```sh
# Remove local or remote worktree (NAME or PROJECT/NAME), delete merged branch,
# and close the Rex tab or session
rws rm fix-auth
rws rm bench-gpu --host linux-box

# Prune cached remote clones that have no active worktrees
rws gc --host linux-box
```

Local `rws rm` refuses dirty worktrees and keeps unmerged branches (checking
GitHub via `gh` for squash-merged pull requests). Remote `rws rm --host` runs
`git branch -d` without calling `gh`. Pass `--force` only when the user
explicitly asks to discard uncommitted or unmerged work.
