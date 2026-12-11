# Quickstart

## Prerequisites

- [Rex](https://www.superlogical.com/rex) installed and running
- `git`
- Optional: [GitHub CLI (`gh`)](https://cli.github.com/) for `rws pr` and
  squash-merge branch cleanup

No other CLI tools (`fd`, `bat`, `tree`, `delta`, or `rsync`) are required.

## 1. Install `rws`

With Go (1.25+):

```sh
go install github.com/RyanSaxe/rex-workspace/cmd/rws@latest
```

Prebuilt archives for macOS and Linux (`amd64` and `arm64`) are published on
[GitHub Releases](https://github.com/RyanSaxe/rex-workspace/releases).

## 2. Initialize config, Lua integration, and agent skill

```sh
rws init --skill
```

This writes three files without overwriting an existing `config.toml`:

- `~/.config/rws/config.toml`
- `~/.config/rex/rws.lua`
- `~/.agents/skills/rws/SKILL.md`

Edit `~/.config/rws/config.toml` and set your default coding agent:

```toml
agent = "claude" # claude, codex, agy, pi, copilot, or a custom [agents.<name>]
open_as = "tab"  # tab (inside project session) or session (standalone)
```

## 3. Enable popups in Rex

Add `require("rws").setup(...)` to `~/.config/rex/init.lua`. Keybindings are
entirely opt-in:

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

Reload Rex with `rex config reload`.

## 4. Create your first worktree

From inside any git repository:

```sh
rws new fix-login --prompt "Investigate the redirect loop"
```

`rws` creates a worktree under `~/worktrees/<repo>/fix-login`, copies
git-ignored files (like `.env`), trusts the folder for your agent, and opens a
Rex tab running your agent alongside a shell pane.

Press `Alt-O` (or run `rws pick go`) to jump across folders, worktrees,
sessions, and live agents, press `Ctrl-F` on any row to drill into its files
with syntax-highlighted previews, and run `rws rm fix-login` when done.
