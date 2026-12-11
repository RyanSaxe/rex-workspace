# rex-workspace

Workspace primitives and the `rws` CLI for [Rex](https://www.superlogical.com/rex):
git worktrees, pane layouts, coding-agent launchers, fuzzy terminal popups, and
reusable Go libraries.

## Install

With Go (1.25+):

```sh
go install github.com/RyanSaxe/rex-workspace/cmd/rws@latest
```

With Nix:

```sh
nix run github:RyanSaxe/rex-workspace -- --help
```

## Quick start

Configure your default coding agent in `~/.config/rws/config.toml`:

```toml
agent = "claude" # claude, codex, or agy
open_as = "tab"  # tab (in project session) or session (standalone)
```

Common commands:

```sh
rws new fix-login --prompt "Fix redirect loop"  # worktree + branch + agent
rws pr 123                                      # check out PR in a worktree
rws open ~/Projects/api                         # jump to or open a folder's place
rws tab . -- htop                               # run a command in a new tab
rws ls                                          # list worktrees and agent states
rws rm fix-login                                # remove worktree, branch and tab
rws pick agents                                 # fuzzy popup over running agents
```

## Rex Lua integration

Copy `lua/rws.lua` into `~/.config/rex/` (or add it to `package.path`) and call
it from `~/.config/rex/init.lua`:

```lua
require("rws").setup()
```

This registers `rws_pick`, `rws_go`, `rws_agents`, and `close_float`, and binds
`Alt-W` (worktrees), `Alt-S` (sessions), `Alt-A` (agents), and `Alt-/` (keys).

## Go library packages

Every core package is exported so you can build custom Rex workflows and popups
on top of it:

- `github.com/RyanSaxe/rex-workspace/rex`: Rex sessions, tabs, panes, snapshots,
  focus, keymaps, and event streaming.
- `github.com/RyanSaxe/rex-workspace/popup`: Shared Bubble Tea fuzzy popup frame
  with fzf matching, tabs, live previews, and inline prompts.
- `github.com/RyanSaxe/rex-workspace/layout`: TOML pane layout parser and shell
  quoting.
- `github.com/RyanSaxe/rex-workspace/kitty`: Kitty graphics Unicode placeholder
  rendering.
- `github.com/RyanSaxe/rex-workspace/markdown`: Terminal Markdown renderer with
  Kitty images and Mermaid diagrams.
- `github.com/RyanSaxe/rex-workspace/agents`: Coding-agent settings reader,
  prompt formatter, and workspace trust writer (Claude Code, Codex, Antigravity).
- `github.com/RyanSaxe/rex-workspace/worktree`: Git worktree lifecycle,
  ignored-file copying, and GitHub squash-merge branch cleanup.

## Agent skill

Install the `rws` skill from `skills/rws/SKILL.md` so coding agents know how to
create, inspect, and remove worktrees with `rws`.
