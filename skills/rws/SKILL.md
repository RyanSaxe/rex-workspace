---
name: rws
description: Create, list, inspect and clean up git worktrees and coding-agent sessions in Rex using `rws`. Use when isolating work in a git worktree, launching another agent in parallel, or cleaning up finished worktrees.
---

# Rex Workspace (`rws`)

`rws` manages git worktrees under `~/worktrees/PROJECT/NAME` and opens them as
tabs or sessions in Rex with a coding agent ready.

## Start a worktree agent

```sh
rws new NAME --agent claude --prompt "…"
```

- `NAME` becomes both the branch name and folder name; use short kebab-case.
- Pass `--base origin/main` after fetching when branching from an updated base.
- Pass agent-specific flags after `--` (for example,
  `rws new fix-auth -- --effort high`).
- Run by an agent (non-TTY stdout), `rws new` opens the tab or session in the
  background without switching the user's active view. Outside Rex it creates
  the worktree and prints its path.
- `rws pr NUMBER` checks out pull request `NUMBER` into its own worktree.

## Inspect and run commands

- `rws ls` (or `rws ls --json`) lists worktrees with branch, dirty flag and Rex
  agent status (`blocked`, `error`, `done`, `working`, `idle`, `open`).
- `rws tab DIR -- COMMAND...` runs `COMMAND` in a new tab of `DIR`'s Rex place.

## Clean up

```sh
rws rm NAME
```

`rws rm` removes the worktree, deletes the branch once merged (checking GitHub
for squash-merged pull requests), and closes its Rex tab or session. Pass
`--force` only when the user explicitly asks to discard uncommitted or unmerged
work.
