# rex-workspace

Workspace primitives and the `rws` CLI for [Rex](https://www.superlogical.com/rex):
local and multi-host git worktrees, coding-agent orchestration, fuzzy terminal
popups, and reusable Go packages.

![rws Go popup showing worktrees, agent statuses, and live terminal preview](assets/go-popup.png)

## Prerequisites

- [Rex](https://www.superlogical.com/rex) and `git`
- Optional: [GitHub CLI (`gh`)](https://cli.github.com/) for `rws pr` and
  squash-merge branch checks

No other CLI tools (`fd`, `bat`, `tree`, `delta`, or `rsync`) are required.

## Install

```sh
go install github.com/RyanSaxe/rex-workspace/cmd/rws@latest
```

Prebuilt binaries for macOS and Linux (`amd64` / `arm64`) are published on
[GitHub Releases](https://github.com/RyanSaxe/rex-workspace/releases).

## Quickstart

```sh
# Write ~/.config/rws/config.toml, ~/.config/rex/rws.lua, and the agent skill
rws init --skill

# Local worktree + branch + agent tab (copies .env and git-ignored files)
rws new fix-oauth --prompt "Fix redirect loop"

# Remote worktree on any configured Rex host (syncs ignored files over Rex)
rws new eval-run --host gpu --agent claude --prompt "Run the eval suite"

# Inspect worktrees and live coding agents across every Rex host
rws ls --all
rws agents --all
rws send gpu:myrepo/eval-run "Summarize failures" --wait-idle

# Open the 4-tab Go popup (Folders, Worktrees, Sessions, Agents) + Ctrl-F Files
rws pick go
```

Wire opt-in keybindings in `~/.config/rex/init.lua`:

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

## Documentation

- [Quickstart](docs/getting-started/quickstart.md)
- [Configuration](docs/guides/configuration.md) (agents, layouts, themes,
  `file_preview`, header art)
- [Multi-host workflows](docs/guides/multi-host.md) (`--host`, `--sync`,
  `rws agents`, `rws send`, `rws gc`)
- [Building custom popups and tools](docs/guides/custom-popups.md) (Go
  packages: `rex`, `popup`, `layout`, `worktree`, `agents`, `kitty`, `markdown`)
- [CLI and Lua reference](docs/reference/cli.md)
