# Documentation

`rex-workspace` provides the `rws` CLI, the `lua/rws.lua` Rex module, an agent
skill, and reusable Go packages for building Rex workspace tools and popups.

## Getting started

- [Quickstart](getting-started/quickstart.md): install `rws`, run `rws init`,
  wire `lua/rws.lua`, and launch your first worktree and Go popup.

## Guides

- [Configuration](guides/configuration.md): customize agents, worktree roots,
  custom layouts, header art, scan roots, bookmarks, and syntax previewers.
- [Multi-host workflows](guides/multi-host.md): spin up worktrees on remote Rex
  servers, sync ignored or dirty files, discover agents across hosts, and send
  messages with `--wait-idle`.
- [Building custom popups and tools](guides/custom-popups.md): import the
  exported Go packages (`rex`, `popup`, `layout`, `worktree`, `agents`, `kitty`,
  `markdown`) to build your own Rex tooling.

## Reference

- [CLI and Lua reference](reference/cli.md): every `rws` command, flag, exit
  behavior, and `lua/rws.lua` option.
