# CLI and Lua reference

## Commands

| Command | Purpose |
| --- | --- |
| `rws open DIR [--layout NAME] [--tab \| --session] [--client ID]` | Focus an existing Rex place for `DIR`, or open a new one. |
| `rws tab DIR -- COMMAND...` | Run `COMMAND` in a new tab inside `DIR`'s Rex place. |
| `rws new NAME [--host LABEL] [--sync none\|ignored\|dirty] [--agent CLI] [--prompt TEXT] [--base REF] [--layout NAME] [--tab \| --session] [-- FLAGS...]` | Create a local or remote git worktree and start an agent workspace. |
| `rws pr NUMBER [--agent CLI] [--prompt TEXT] [--layout NAME] [--tab \| --session] [-- FLAGS...]` | Check out GitHub PR `NUMBER` into a worktree and open a workspace. |
| `rws ls [--host LABEL \| --all] [--json]` | List worktrees and live Rex agent states locally, on one host, or across all hosts. |
| `rws rm NAME [--host LABEL] [--force]` | Close the Rex place, remove the worktree, and delete the branch once merged (or immediately with `--force`). |
| `rws gc --host LABEL` | Prune unused cached repository clones under `~/.local/share/rws/repos` on a remote host. |
| `rws agents [--host LABEL \| --all] [--json]` | List active coding agents locally, on one host, or across all hosts. |
| `rws send TARGET TEXT [--wait-idle] [--timeout 5m]` | Send `TEXT` and Enter to a local or remote agent pane (`host:label`, `host:session/block`, `label`, or `block_id`). |
| `rws agent` | Print the configured agent's current model and effort level. |
| `rws pick go\|worktrees\|sessions\|agents\|files\|keys [--json] [--client ID]` | Open a fuzzy popup (`--json` prints Rex palette JSON for `go`, `worktrees`, or `agents`). |
| `rws init [--skill]` | Write default `config.toml`, `~/.config/rex/rws.lua`, and optionally `~/.agents/skills/rws/SKILL.md`. |

## Popup keybindings

Inside `rws pick go` (and `worktrees`, `sessions`, `agents`):

- `Tab` / `Shift-Tab`: switch tabs (`Folders`, `Worktrees`, `Sessions`, `Agents`)
- `Enter`: go to the selected folder, worktree, session, or agent pane
- `Ctrl-F`: push the 3-tab `Files` popup (`Files`, `Hidden`, `Ignored`) on
  `Folders`, `Worktrees`, or `Sessions`
- `Ctrl-G`: open `git diff` (using git's configured pager) in a Rex tab on
  `Folders`, `Worktrees`, or `Sessions`
- `Ctrl-X`: remove the selected worktree (`Worktrees`) or close the selected
  session (`Sessions`)
- `Ctrl-U` / `Ctrl-D`: scroll the preview pane
- `Ctrl-R`: refresh the current tab
- `Esc`: clear filter, pop the top popup, or close

Inside `rws pick files`:

- `Tab` / `Shift-Tab`: switch between `Files`, `Hidden`, and `Ignored`
- `Enter`: open the selected file in `$EDITOR` (or `editor` from `config.toml`)
  in a Rex tab

## `lua/rws.lua` API

```lua
local rws = require("rws")

rws.setup({
  -- Path to the rws binary (default: "rws").
  binary = "rws",
  -- Optional floating popup bounds: { x, y, width, height } as fractions of the window.
  bounds = { 0.08, 0.08, 0.84, 0.84 },
  -- Optional keybindings; omitted keys are not bound.
  keybinds = {
    go = "alt+o",
    worktrees = "alt+w",
    sessions = "alt+s",
    agents = "alt+a",
    files = "alt+f",
    keys = "alt+/",
  },
})
```

`rws.setup` registers these named Rex commands whether or not `keybinds` is set:

- `rws_pick` (takes `args.name`: `"go"`, `"worktrees"`, `"sessions"`, `"agents"`,
  `"files"`, or `"keys"`)
- `rws_go` (native Rex palette backed by `rws pick go --json`)
- `rws_agents` (native Rex palette backed by `rws pick agents --json`)
- `close_float` (closes the active floating popup)
