# Documentation

`rex-workspace` ships the `rws` CLI, the `lua/rws.lua` Rex module, an agent
skill, and public Go packages for building Rex workspace tools and popups.

## Getting started

- [Quickstart](getting-started/quickstart.md): install `rws`, run `rws init`,
  wire `lua/rws.lua`, and launch your first worktree and Go popup.

## Guides

- [Configuration](guides/configuration.md): customize agents, worktree roots,
  pane layouts, header art, scan roots, bookmarks, and syntax previewers.
- [Multi-host workflows](guides/multi-host.md): provision worktrees on remote
  Rex hosts, sync ignored or dirty files, discover agents across hosts, and
  send messages with `--wait-idle`.
- [Building custom popups and tools](guides/custom-popups.md): import the
  exported Go packages (`rex`, `popup`, `layout`, `worktree`, `agents`, `kitty`,
  `markdown`) in your own Go binaries.

## Concepts

- [Architecture](concepts/architecture.md): how places, single-call Rex
  snapshots, remote sync over Rex, and theme-following popups work without a
  local state database.

## Reference

- [CLI and Lua reference](reference/cli.md): every `rws` command, flag, JSON
  output format, popup keybinding, environment variable, and `lua/rws.lua`
  option.
