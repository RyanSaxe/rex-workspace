# Multi-host workflows

Because every `rex` CLI command accepts `-S <host>`, `rws` provisions
worktrees, launches agents, inspects status, and sends follow-up prompts across
remote Rex servers without SSH keys or `rsync`.

## Prerequisites

- Configure your remote hosts in Rex so `rex hosts --json` lists them by label
  (for example `gpu` or `devbox`).
- Each remote host needs `git` and whatever coding agent CLI you plan to launch
  there.

## Create a remote worktree

From inside a local repository, pass `--host <label>`:

```sh
rws new train-v2 --host gpu --agent claude --prompt "Run the eval suite"
```

Pass `--base <ref>` to branch from a specific ref (default `HEAD`), and
`--tab` or `--session` to override `open_as`.

What `rws` does on the remote host:

1. **Caches the repository** at `~/.local/share/rws/repos/<owner>/<repo>`
   (derived from `origin`, or `local/<repo>` when no `origin` is configured).
   - If the clone already exists, `rws` runs `git fetch --all --prune`.
   - If `origin` is missing or unreachable from the remote host, `rws` creates a
     local `git bundle` of `HEAD`, transfers it over Rex, and clones or fetches
     from the bundle.
2. **Creates a worktree** at `~/worktrees/<repo>/<name>` on branch `<name>`.
3. **Syncs local files** according to `--sync`:
   - `ignored` (default): streams local git-ignored files (such as `.env`) into
     the remote worktree as a gzipped tar archive over Rex.
   - `dirty`: streams both git-ignored files and local modified or untracked
     files.
   - `none`: skips file transfer.
4. **Opens a Rex place** on the remote host running your layout and agent (as a
   named tab inside the project's session when `open_as = "tab"`, or as its own
   session when `open_as = "session"`), and prints `<host>:<remote-path>` to
   stdout on success.

Unlike local `rws new`, remote provisioning does not edit agent trust files on
the remote host.

## List worktrees and agents across hosts

```sh
# Local worktrees
rws ls

# Worktrees on one remote host, or across local and every configured host
rws ls --host gpu
rws ls --all --json

# Running coding agents on one host or across every configured Rex host
rws agents --host gpu
rws agents --all
rws agents --all --json
```

Pass `--host local` to restrict a query to the local server explicitly.

Each agent entry includes its host label, `session_id`, `block_id`, workspace
`label`, `folder`, `app`, `title`, `status` (`working`, `idle`, `done`,
`blocked`, `error`), and last `updated` timestamp. Discovery via `rws agents`
and label-targeted `rws send` matches panes reporting Rex OSC 7501
`program_status`; any other terminal pane can still be targeted directly by its
exact `block_id`.

## Send messages to agents

Send a follow-up prompt to any local or remote agent:

```sh
rws send gpu:myrepo/train-v2 "Summarize the failing test cases"
```

Target formats accepted by `rws send`:

- `host:label` (for example `gpu:myrepo/train-v2` or `local:myrepo/fix-auth`)
- `host:session_id/block_id` (exact IDs from `rws agents --all --json`)
- `label` or `block_id` without a host prefix, which searches local and every
  configured Rex host and succeeds when the match is unambiguous

Add `--wait-idle` (with optional `--timeout`, default `5m`) to wait for the
target block's `program_status` to become `idle`, `done`, `blocked`, or `error`
before submitting:

```sh
rws send gpu:myrepo/train-v2 "Now open a draft PR" --wait-idle --timeout 10m
```

## Remove remote worktrees and prune caches

```sh
# Remove a remote worktree (accepts NAME or PROJECT/NAME), branch, and Rex place;
# keeps the cached clone under ~/.local/share/rws/repos for fast reuse
rws rm train-v2 --host gpu
rws rm myrepo/train-v2 --host gpu --force

# Prune cached clones under ~/.local/share/rws/repos that have no active worktrees
rws gc --host gpu
```

Without `--force`, `rws rm --host` runs `git worktree remove` and
`git branch -d` on the remote host (it does not call `gh` remotely). With
`--force`, it passes `--force` and `git branch -D`.
