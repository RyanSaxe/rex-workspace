# rex-workspace

Workspace primitives and the `rws` CLI for
[Rex](https://www.superlogical.com/rex): local and multi-host git worktrees,
coding-agent orchestration, fuzzy terminal popups, and reusable Go packages.

![rws Go popup showing worktrees, agent statuses, and live terminal preview](assets/go-popup.png)

## What it provides

- **Local git worktrees:** `rws new`, `rws pr`, `rws ls`, and `rws rm` manage
  worktrees under `~/worktrees/<repo>/<name>`, copy git-ignored files like
  `.env`, trust folders for configured coding agents, and check GitHub for
  squash-merged branches before cleanup.
- **Multi-host Rex workflows:** Pass `--host <label>` to spin up worktrees on
  any remote Rex server, stream ignored or dirty files over Rex (no SSH or
  `rsync`), inspect agents with `rws agents --all`, and send queued follow-ups
  with `rws send --wait-idle`.
- **Fuzzy terminal popups:** `rws pick` provides a 4-tab Go popup (`Folders`,
  `Worktrees`, `Sessions`, `Agents`) with live terminal and git previews,
  `Ctrl-S` inline agent messaging, `Ctrl-F` file drill-down with syntax
  highlighting, and a Rex keymap viewer.
- **Reusable Go packages:** Import `rex`, `popup`, `pickers`, `layout`,
  `worktree`, `agents`, `kitty`, and `markdown` to build or extend custom Rex
  tools and popups (including `popup.Combine` over the built-in `pickers`).

Only [Rex](https://www.superlogical.com/rex) and `git` are required at runtime
(plus optional [GitHub CLI (`gh`)](https://cli.github.com/) for `rws pr` and
squash-merge checks). No `fd`, `bat`, `tree`, `delta`, or `rsync` is needed.

## Install

```sh
go install github.com/RyanSaxe/rex-workspace/cmd/rws@latest
```

Prebuilt binaries for macOS and Linux (`amd64` and `arm64`) are published on
[GitHub Releases](https://github.com/RyanSaxe/rex-workspace/releases).

## Quick start

```sh
# Write ~/.config/rws/config.toml, ~/.config/rex/rws.lua, and the agent skill
rws init --skill

# Create a local worktree, branch, and Rex agent tab (copies .env and ignored files)
rws new fix-oauth --agent claude --prompt "Fix redirect loop"

# Create a remote worktree on any configured Rex host (syncs ignored files over Rex)
rws new eval-run --host gpu --agent claude --prompt "Run the eval suite"

# Inspect worktrees and live coding agents across every Rex host
rws ls --all
rws agents --all
rws send gpu:myrepo/eval-run "Summarize failures" --wait-idle

# Open the 4-tab Go popup (Folders, Worktrees, Sessions, Agents) + Ctrl-F Files
rws pick go
```

Wire opt-in keybindings in `~/.config/rex/init.lua` and run `rex config reload`:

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

## Architecture

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architecture-dark.svg">
  <img alt="rex-workspace architecture showing the rws CLI, Rex Lua module, and custom Go tools built on public Go packages that talk directly to local Rex servers, remote Rex hosts, git repositories, and optional GitHub CLI without a local state database." src="docs/assets/architecture-light.svg">
</picture>

## Documentation

Browse the full index in [docs/README.md](docs/README.md):

- [Quickstart](docs/getting-started/quickstart.md): install `rws`, configure a
  default agent, wire `lua/rws.lua`, and launch your first worktree.
- [Configuration](docs/guides/configuration.md): agents, pane layouts, themes,
  `file_preview`, scan roots, bookmarks, and header art.
- [Multi-host workflows](docs/guides/multi-host.md): `--host`, `--sync`,
  `rws agents`, `rws send --wait-idle`, and `rws gc`.
- [Building custom popups and tools](docs/guides/custom-popups.md): use the
  exported Go packages in your own Rex tooling.
- [Architecture](docs/concepts/architecture.md): places, single-call snapshots,
  stateless design, and remote sync over Rex.
- [CLI and Lua reference](docs/reference/cli.md): every command, flag, JSON
  shape, popup keybinding, environment variable, and `lua/rws.lua` option.
