# CLI and Lua reference

Complete reference for `rws` commands, flags, JSON outputs, popup keybindings,
environment variables, and the `lua/rws.lua` Rex module.

## Commands

| Command | Purpose |
| --- | --- |
| `rws open DIR [--layout NAME] [--tab \| --session] [--client ID]` | Focus an existing Rex place for `DIR`, or open a new one using `NAME` (default `agent`). |
| `rws tab DIR -- COMMAND [ARGS...]` | Run `COMMAND` in a new tab inside `DIR`'s Rex place (creating the place if needed). |
| `rws new NAME [--host LABEL] [--sync none\|ignored\|dirty] [--agent CLI] [--prompt TEXT] [--base REF] [--layout NAME] [--tab \| --session] [-- FLAGS...]` | Create a local or remote git worktree and open an agent workspace. |
| `rws pr NUMBER [--agent CLI] [--prompt TEXT] [--layout NAME] [--tab \| --session] [-- FLAGS...]` | Check out GitHub PR `NUMBER` into `~/worktrees/<repo>/pr-<NUMBER>` (or focus its existing worktree) and open a workspace. |
| `rws ls [--host LABEL \| --all] [--json]` | List worktrees and live Rex agent states locally, on one host, or across all hosts. |
| `rws rm NAME [--host LABEL] [--force]` | Remove a local or remote worktree (`NAME` or `PROJECT/NAME`), delete its branch once merged (or immediately with `--force`), and close its Rex place. |
| `rws gc --host LABEL` | Prune unused cached clones under `~/.local/share/rws/repos` on a remote host. |
| `rws agents [--host LABEL \| --all] [--json]` | List active coding agents locally, on one host, or across all hosts. |
| `rws send TARGET TEXT [--wait-idle] [--timeout 5m]` | Send `TEXT` and Enter to a local or remote pane (`host:label`, `host:session/block`, `label`, or `block_id`). |
| `rws agent` | Print the configured agent's command, model, and effort level. |
| `rws pick go\|worktrees\|sessions\|agents\|files\|keys [--json] [--client ID]` | Open a fuzzy popup, or print Rex command-palette JSON (`--json` supports `go`, `worktrees`, and `agents`). |
| `rws init [--skill]` | Write `~/.config/rex/rws.lua`, starter `~/.config/rws/config.toml` (if missing), and optionally `~/.agents/skills/rws/SKILL.md`. |
| `rws version` / `rws --version` | Print the `rws` build version. |

Run `rws <command> --help` (or `rws help <command>`) for command-specific flags
and examples.

### Command behavior notes

- **Non-TTY background mode and stdout:** When stdout is not a TTY (for example
  when invoked by a coding agent), `rws open`, `rws new`, `rws pr`, and
  `rws tab` create the tab or session in the background without switching the
  user's active Rex view (`rws open`, `rws new`, and `rws pr` print the
  directory path to stdout). Remote `rws new --host <label>` prints
  `<host>:<remote-path>` to stdout on success. Passing `--client ID` to
  `rws open` always focuses that client.
- **Worktree naming:** `NAME` in `rws new` must be a single path segment (no `/`
  or spaces). `rws rm` accepts either `NAME` (preferring the current repo when
  multiple projects share a name) or `PROJECT/NAME`.
- **Branch deletion safety:** Local `rws rm` refuses dirty worktrees without
  `--force` and keeps unmerged branches unless `git branch -d` succeeds or
  `gh pr view` reports the branch's pull request as `MERGED`. Remote
  `rws rm --host` runs `git branch -d` (or `-D` with `--force`) without calling
  `gh`.
- **Extra agent flags:** Pass agent-specific flags after `--` in `rws new` or
  `rws pr` (for example `rws new fix-auth -- --effort high`).
- **PR number and template variable:** `rws pr` validates that `NUMBER` is a
  positive integer before invoking `gh`, and sets `{pr}` to
  `<owner>/<repo>/pr/<NUMBER>` for custom layouts.
- **`rws send` targeting:** `host:label` and `host:session_id/block:id` query
  only `host` (use `local:` to restrict to the local server). Omitting a host
  prefix queries local and all configured Rex hosts. Label matching targets
  panes reporting OSC 7501 `program_status`; exact `block_id` matches any pane.
  `--wait-idle` waits until status is `idle`, `done`, `blocked`, or `error`
  (default `--timeout 5m`).

## JSON output formats

### `rws ls --json`

Returns an array of worktree entries:

```json
[
  {
    "host": "local",
    "project": "rex-workspace",
    "name": "fix-oauth",
    "path": "/Users/you/worktrees/rex-workspace/fix-oauth",
    "branch": "fix-oauth",
    "dirty": false,
    "state": "idle",
    "updated": "2026-04-10T18:22:01Z",
    "subject": "Handle redirect loop"
  }
]
```

### `rws agents --json`

Returns an array of active agent panes, sorted by most recent activity:

```json
[
  {
    "host": "gpu",
    "session_id": "session:01...",
    "block_id": "block:01...",
    "label": "myrepo/eval-run",
    "folder": "/home/you/worktrees/myrepo/eval-run",
    "app": "claude",
    "title": "Run the eval suite",
    "status": "working",
    "updated": "2026-04-10T18:25:14Z"
  }
]
```

### `rws pick go|worktrees|agents --json`

Returns an array of Rex command-palette items (`id`, `title`, and optional
`subtitle`, `icon`, `detail`, `session_id`, `window_id`, `block_id`) consumed
by `rws_go` and `rws_agents` in `lua/rws.lua`.

## Popup keybindings

### Shared navigation (every `rws pick` popup)

| Key | Action |
| --- | --- |
| Type text | Fuzzy-filter the active tab (fzf matching). |
| `Backspace` / `Ctrl-W` | Delete a character or word from the filter. |
| `Up` / `Down`, `Ctrl-P` / `Ctrl-N`, `Ctrl-K` / `Ctrl-J`, mouse wheel | Move selection. |
| Left click | Select and run `Enter` on the clicked row. |
| `Tab` / `Shift-Tab` | Switch to the next or previous tab. |
| `Ctrl-U` / `Ctrl-D` | Scroll the preview pane up or down half a page. |
| `Ctrl-R` | Refresh all tabs and header art. |
| `Right` / `Left` (narrow view) | Switch between list and preview on narrow screens. |
| `Esc` | Clear filter, pop a stacked popup, or close. |
| `Ctrl-C` | Quit immediately. |

### `rws pick go` (`worktrees`, `sessions`, `agents`)

`go`, `worktrees`, `sessions`, and `agents` open the same 4-tab popup
(`Folders`, `Worktrees`, `Sessions`, `Agents`) starting on the named tab.

| Key | Tabs | Action |
| --- | --- | --- |
| `Enter` | All | Focus or open the selected folder, worktree, session, or agent pane. |
| `Ctrl-F` | `Folders`, `Worktrees`, `Sessions` | Push the 3-tab `Files` popup (`Files`, `Hidden`, `Ignored`) with git status tags and file ages. |
| `Ctrl-T` | `Worktrees` | Create and open a new worktree interactively (prompts for name, agent/flags, and prompt). |
| `Ctrl-G` | `Worktrees` | Open `git diff --merge-base <default-branch>` inline in `delta` (or `less -RX`), returning to the popup on `q`. |
| `Ctrl-O` | `Worktrees` | Open the worktree branch's open GitHub PR in the browser (when `gh` finds one). |
| `Ctrl-X` | `Worktrees` | Remove the selected worktree (prompts `(y/N)` to force-remove if dirty) and reload. |
| `Ctrl-X` | `Folders`, `Sessions` | Close an open Rex place (prompts `(y/N)` confirmation) and reload. |
| `Ctrl-S` | `Agents` | Prompt for a message and send it inline to the selected agent pane (`rex send` + `Enter`) without leaving the popup. |

### `rws pick files` and `rws pick keys`

- `rws pick files`: Opens the 3-tab `Files` popup (`Files`, `Hidden`,
  `Ignored`) in the current directory. Press `Enter` to open the selected file
  in your configured `editor` (via the `file` layout) in a Rex tab.
- `rws pick keys`: Displays every active Rex keybinding, its action title and
  arguments, and the config source line.

## Environment variables

| Variable | Effect |
| --- | --- |
| `RWS_CONFIG_DIR` | Overrides the config directory (default `$XDG_CONFIG_HOME/rws` or `~/.config/rws`). |
| `XDG_CONFIG_HOME` | Base config directory when `RWS_CONFIG_DIR` is unset. |
| `XDG_CACHE_HOME` | Base cache directory for extracted Rexie art (default `~/.cache/rws`). |
| `VISUAL`, `EDITOR` | Fallback editor when `editor` is unset in `config.toml` (final fallback: `vi`). |
| `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `ANTIGRAVITY_APP_DATA_DIR` | Override agent config locations read by `rws agent` and updated by folder trust. |
| `REX_SESSION`, `REX_BLOCK` | Used by `rex.Detect` to identify the current Rex session and pane. |

## `lua/rws.lua` API

```lua
local rws = require("rws")

rws.setup({
  -- Path to the rws binary (default: "rws").
  binary = "rws",
  -- Floating popup bounds: { x, y, width, height } as fractions of the window.
  bounds = { 0.08, 0.08, 0.84, 0.84 },
  -- Optional keybindings; omitted, empty, or false entries are not bound.
  -- Valid targets: go, worktrees, sessions, agents, files, keys, rws_go, rws_agents.
  -- Unknown target names raise an error at setup time.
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

`rws.setup` always registers these named Rex actions, whether or not `keybinds`
is passed:

- `rws_pick`: opens a floating `rws pick` popup (takes `args.name`: `"go"`,
  `"worktrees"`, `"sessions"`, `"agents"`, `"files"`, or `"keys"`). Pressing
  the same popup's keybind while it is focused closes it instead of reopening.
- `rws_go`: opens Rex's native command palette populated by `rws pick go --json`
  and runs `rws open` on the chosen folder or worktree.
- `rws_agents`: opens Rex's native command palette populated by
  `rws pick agents --json` and focuses the chosen agent pane.
- `close_float`: closes the active floating layer.

Exported helper functions on `require("rws")` for custom `init.lua` actions:

- `rws.open_float(label, command, cwd, bounds)`: opens `command` in a floating
  Rex layer that closes on exit (default `bounds = { 0.08, 0.08, 0.84, 0.84 }`).
  If the focused floating layer already has `label`, closes it instead.
- `rws.float_of(block_id)`: returns `layer_id, label` for the floating layer
  holding `block_id`, or `nil, ""` when not in a float.
- `rws.pick_json(binary, name)`: runs `<binary> pick <name> --json` and returns
  the decoded palette item table.
