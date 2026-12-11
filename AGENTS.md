# Working in this repository

`rex-workspace` provides reusable Go packages for Rex workspaces and popups plus
the standalone `rws` CLI, `lua/rws.lua`, and `skills/rws/SKILL.md`.

## Layout

- `rex/`: Rex server adapter, Lua scripts (`snapshot.lua`, `focus.lua`), places
  and statuses.
- `popup/`: Shared Bubble Tea fuzzy popup frame and fzf matcher.
- `layout/`: TOML pane layout loader and shell quoting.
- `kitty/`: Kitty graphics Unicode placeholders.
- `markdown/`: Terminal Markdown renderer with inline images and Mermaid.
- `agents/`: Agent CLI settings, prompt formatting and workspace trust.
- `worktree/`: Git worktree helpers and squash-merge branch cleanup.
- `internal/cli/` and `cmd/rws/`: Standalone `rws` CLI binary.
- `lua/rws.lua`: Drop-in Rex Lua module.
- `skills/rws/SKILL.md`: Portable Agent Skill for `rws`.

## Checks

Run before committing:

```sh
prek run --all-files
go test -race ./...
```

Keep personal workflow tools (status bars, note vaults, PR inboxes, window
managers, mascots) out of this repository. Consumers compose those on top of the
exported packages.
