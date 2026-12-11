# Multi-host workflows

Because every `rex` CLI command accepts `-S <host>`, `rws` can provision
worktrees, launch agents, inspect status, and send follow-up prompts across any
remote Rex server without SSH or `rsync`.

## Prerequisites

Configure your remote Rex hosts so `rex hosts --json` lists them by label (for
example `gpu` or `devbox`). Each remote host needs `git` and whatever coding
agent CLI you plan to run there.

## Create a remote worktree

From inside a local repository, pass `--host <label>`:

```sh
rws new train-v2 --host gpu --agent claude --prompt "Run the eval suite"
```

What `rws` does on the remote host:

1. Clones the repository into `~/.local/share/rws/repos/<owner>/<repo>` if it
   is not already cached (otherwise runs `git fetch --all --prune`).
   - If the remote cannot reach `origin` (or the repo is local-only), `rws`
     creates a `git bundle` locally, streams it over Rex, and clones from the
     bundle.
2. Creates a worktree at `~/worktrees/<repo>/<name>` on branch `<name>`.
3. Syncs files according to `--sync`:
   - `ignored` (default): copies local git-ignored files (like `.env`) into the
     remote worktree as a gzipped tar stream over Rex.
   - `dirty`: copies both git-ignored files and local modified/untracked files.
   - `none`: skips file transfer.
4. Opens a Rex session or tab on the remote host running your layout and agent.

## List worktrees and agents across hosts

```sh
# Local worktrees
rws ls

# Worktrees on one remote host, or across local + every configured host
rws ls --host gpu
rws ls --all --json

# Running coding agents across every configured Rex host
rws agents --all
rws agents --all --json
```

Each agent row includes its host label, session ID, block ID, workspace label,
app name, and live Rex `program_status` (`working`, `idle`, `done`, `blocked`,
`error`). Discovery via `rws agents` and label-targeted `rws send` requires the
agent to report Rex OSC 7501 `program_status`; any other terminal pane can still
be targeted directly by its exact `block_id`.

## Send messages to agents

Send a follow-up prompt to any local or remote agent:

```sh
rws send gpu:myrepo/train-v2 "Summarize the failing test cases"
```

Target formats accepted by `rws send`:

- `host:label` (for example `gpu:myrepo/train-v2`)
- `host:session/block` (exact IDs from `rws agents --all --json`)
- `label` or `block_id` when unambiguous across discovered agents

Add `--wait-idle` (with optional `--timeout 10m`, default `5m`) to wait for the
target block's `program_status` to become `idle`, `done`, `blocked`, or `error`
before sending:

```sh
rws send gpu:myrepo/train-v2 "Now open a draft PR" --wait-idle --timeout 10m
```

## Remove worktrees and garbage-collect caches

```sh
# Removes the remote worktree, branch, and Rex place; keeps the cached clone fast for reuse
rws rm train-v2 --host gpu

# Prunes cached clones under ~/.local/share/rws/repos that have no active worktrees
rws gc --host gpu
```
