# Configuration

`rws` reads `~/.config/rws/config.toml` (or `$RWS_CONFIG_DIR/config.toml`,
falling back to `$XDG_CONFIG_HOME/rws/config.toml`). Every setting is optional
except `agent` when starting an agent layout without passing `--agent`.
`config.toml` is strictly validated: unknown keys fail with an error rather
than being silently ignored.

## Full `config.toml` example

```toml
# Default coding agent for `rws new`, `rws pr`, and `rws open` (agent layout).
# Built-in names: claude, codex, agy, pi, copilot.
agent = "claude"

# Default pane layout for `rws new`, `rws pr`, and `rws open` (default: "agent").
layout = "agent"

# Where worktrees open: "tab" (named tab in the project's Rex session) or "session".
open_as = "tab"

# Base directory for local worktrees (default: ~/worktrees).
worktree_root = "~/worktrees"

# Editor used when pressing Enter in the Files popup (default: $VISUAL, $EDITOR, vi).
editor = "nvim"

# Directories scanned (up to depth 4) for git repos in the Folders tab (default: ~).
scan_roots = ["~/Projects", "~/Work"]

# Extra pinned directories shown at the top of the Folders tab.
# You can also list one path per line in ~/.config/rws/bookmarks (# comments ignored).
bookmarks = ["~/dotfiles", "~/notes"]

# Built-in Chroma syntax highlighting theme for the Files popup.
# "terminal16" (default) maps tokens onto your terminal's 16 ANSI colors so
# previews follow your active Rex light or dark theme automatically.
# Any other named Chroma style (such as "catppuccin-mocha" or "github") uses
# 24-bit color.
syntax_theme = "terminal16"

# Optional external file preview command. When set, it overrides built-in Chroma
# highlighting. {file} is passed safely as "$1" to /bin/sh (or appended as "$1"
# when {file} is omitted).
# file_preview = "bat --color=always --style=numbers --line-range=:500 {file}"

# Popup header art (rendered via Kitty graphics in the top-right corner):
# - "auto" (default): uses Rexie extracted from /Applications/Rex.app or
#   ~/Applications/Rex.app on macOS (cached in ~/.cache/rws/rexie.png), or no
#   art when Rex.app is not present.
# - "none": disables header art and keeps terminal ANSI color 4 as the accent.
# - "~/path/to/art.png": draws a custom PNG and picks a matching ANSI accent.
header_image = "auto"

# Optional accent override: a hex color (such as "#89b4fa") or an ANSI color
# slot (such as "5"). When omitted, rws snaps the dominant non-red hue of
# header_image to the nearest ANSI theme slot (2 green, 3 yellow, 4 blue,
# 5 magenta, 6 cyan), or uses ANSI color 4 when no header art is shown.
# accent = "#89b4fa"
```

## Custom coding agents

Add a new agent CLI or override a built-in preset under `[agents.<name>]`:

```toml
[agents.aider]
command = "aider"
args = ["--yes"]
prompt_flag = "--message"

[agents.claude-fast]
command = "claude"
args = ["--model", "sonnet"]
prompt_flag = "--"
settings_kind = "claude"
```

| Field | Default | Purpose |
| --- | --- | --- |
| `command` | section name | Executable name or path (leading `~/` is expanded). |
| `args` | `[]` | Default flags inserted before any `--` extra flags from the CLI. |
| `prompt_flag` | `""` | Flag placed immediately before the prompt string. Setting `prompt_flag = ""` on a built-in override clears the built-in flag (passing the prompt positionally); omitting `prompt_flag` inherits the built-in default. |
| `settings_kind` | `""` | Settings parser used by `rws agent` (`"claude"`, `"codex"`, or `"agy"`). |

Built-in presets:

| Name | Command | `prompt_flag` | `settings_kind` |
| --- | --- | --- | --- |
| `claude` | `claude` | `--` | `claude` |
| `codex` | `codex` | `--` | `codex` |
| `agy` | `agy` | `-i` | `agy` |
| `pi` | `pi` | *(positional)* | *(none)* |
| `copilot` | `copilot` | `-i` | *(none)* |

Once defined, pass `--agent aider` or set `agent = "aider"` in `config.toml`.

### Reporting status from a custom agent (OSC 7501)

`rws agents` and label-targeted `rws send --wait-idle` discover panes that emit
Rex OSC 7501 `program_status` sequences (`working`, `idle`, `done`, `blocked`,
`error`, or `clear`). If your custom agent does not emit OSC 7501 natively,
point `[agents.<name>].command` at a small POSIX wrapper script:

```sh
#!/bin/sh
printf '\033]7501;state=working:app=mybot\033\\'
if mybot-cli "$@"; then
  printf '\033]7501;state=done:app=mybot\033\\'
else
  printf '\033]7501;state=error:app=mybot\033\\'
fi
```

## Custom pane layouts

`rws` ships two built-in layouts:

- `agent`: the configured agent (`{agent} {prompt}`) on the left with a 35%
  right shell split.
- `file`: a single focused pane running `{editor} {file}` (used when opening a
  file from `rws pick files`).

To override a built-in layout or add a new one, create
`~/.config/rws/layouts/<name>.toml` (or `$RWS_CONFIG_DIR/layouts/<name>.toml`):

```toml
[[pane]]
run = "{agent} {prompt}"
focus = true

[[pane]]
split = "right"
size = 40
run = "npm run dev"

[[pane]]
split = "below"
size = 30
```

Each `[[pane]]` after the first splits the pane before it:

| Field | Default | Values |
| --- | --- | --- |
| `run` | `""` | Shell command typed into the pane (omit for a plain login shell). |
| `split` | `"right"` | `"right"`, `"left"`, `"above"`, or `"below"`. |
| `size` | `50` | Percentage (`1`–`99`) of the parent pane given to the new split. |
| `focus` | `false` | Focus this pane after layout creation (the first pane starts focused). |

Available template variables (each word is shell-quoted automatically):
`{agent}`, `{prompt}`, `{editor}`, `{pr}`, `{file}`, `{dir}`, `{name}` (leading
`~/` in `editor` is expanded automatically). Unknown `{placeholder}` tokens fail
fast with an error; shell variables (`${HOME}`), brace expansion (`{a,b}`), and
commands like `awk '{print $1}'` are left untouched.

Set `layout = "<name>"` in `config.toml` to change the default layout, or pass
`--layout <name>` on the command line. `{agent}` and `{prompt}` are populated
automatically whenever any pane in the selected layout references `{agent}` or
`{prompt}` (or when `--agent` or `--prompt` is passed on the command line).
