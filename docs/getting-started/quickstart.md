# Quickstart

Install `rws`, connect it to Rex, and open your first worktree workspace.

## Prerequisites

- [Rex](https://www.superlogical.com/rex) installed and running
- `git`
- Optional: [GitHub CLI (`gh`)](https://cli.github.com/) for `rws pr` and
  squash-merge branch cleanup

No other CLI tools (`fd`, `bat`, `tree`, `delta`, or `rsync`) are required.

## 1. Install `rws`

With Go 1.25 or later:

```sh
go install github.com/RyanSaxe/rex-workspace/cmd/rws@latest
```

Prebuilt archives for macOS and Linux (`amd64` and `arm64`) are also published
on [GitHub Releases](https://github.com/RyanSaxe/rex-workspace/releases).

## 2. Initialize config, Lua integration, and agent skill

```sh
rws init --skill
```

This writes:

- `~/.config/rex/rws.lua` (updated on every run so upgrades stay in sync)
- `~/.config/rws/config.toml` (created only if it does not already exist)
- `~/.agents/skills/rws/SKILL.md` (included when `--skill` is passed)

Edit `~/.config/rws/config.toml` to choose your default coding agent:

```toml
agent = "claude" # claude, codex, agy, pi, copilot, or a custom [agents.<name>]
open_as = "tab"  # "tab" (inside the project's Rex session) or "session"
```

## 3. Wire popups in Rex

Add `require("rws").setup(...)` to `~/.config/rex/init.lua`. Keybindings are
opt-in; omit any key you do not want bound:

```lua
require("rws").setup({
  keybinds = {
    go = "alt+o",
    worktrees = "alt+w",
    sessions = "alt+s",
    agents = "alt+a",
    keys = "alt+/",
  },
})
```

Reload Rex to pick up the module:

```sh
rex config reload
```

## 4. Create and navigate your first worktree

From inside any git repository:

```sh
rws new fix-login --prompt "Investigate the redirect loop"
```

`rws` performs four steps:

1. Creates a git worktree and branch at `~/worktrees/<repo>/fix-login`.
2. Copies git-ignored files (such as `.env`) from the main checkout.
3. Marks the worktree folder as trusted in local Claude Code, Codex, and
   Antigravity configs when those config files exist.
4. Opens a Rex tab running your agent alongside a 35% right shell pane (in the
   background when stdout is not a TTY, so coding agents never steal focus).

Now explore with the popup:

- Press `Alt-O` (or run `rws pick go`) to switch between `Folders`, `Worktrees`,
  `Sessions`, and `Agents` with live terminal and git previews.
- Press `Ctrl-F` on any folder, worktree, or session row to open the 3-tab
  `Files` popup with syntax-highlighted previews.
- Press `Ctrl-G` to open `git diff` in a Rex tab.

When the branch is merged, clean up the worktree, branch, and Rex tab in one
command:

```sh
rws rm fix-login
```

## Next steps

- [Configuration](../guides/configuration.md): customize agents, layouts, scan
  roots, bookmarks, and header art.
- [Multi-host workflows](../guides/multi-host.md): run worktrees and agents on
  remote Rex servers.
- [CLI and Lua reference](../reference/cli.md): inspect every subcommand, flag,
  and popup shortcut.
