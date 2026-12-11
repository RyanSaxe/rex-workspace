# Configuration

`rws` reads `~/.config/rws/config.toml` (or `$RWS_CONFIG_DIR/config.toml`). All
settings are optional except `agent` when starting an agent layout without
`--agent`.

## Full `config.toml` example

```toml
# Default coding agent for `rws new` and `rws pr`.
# Built-in names: claude, codex, agy, pi, copilot.
agent = "claude"

# Where worktrees open: "tab" (tab in the project's Rex session) or "session".
open_as = "tab"

# Base directory for local worktrees (default: ~/worktrees).
worktree_root = "~/worktrees"

# Editor used when pressing Enter in the Files popup (default: $VISUAL, $EDITOR, vi).
editor = "nvim"

# Directories scanned for git repositories in the Go popup's Folders tab (default: ~).
scan_roots = ["~/Projects", "~/Work"]

# Extra pinned directories shown at the top of the Folders tab.
# You can also list one path per line in ~/.config/rws/bookmarks.
bookmarks = ["~/dotfiles", "~/notes"]

# Built-in Chroma syntax highlighting theme for the Files popup.
# "terminal16" (default) follows your active Rex terminal palette automatically.
# Any named Chroma style (such as "catppuccin-mocha" or "github") uses 24-bit color.
syntax_theme = "terminal16"

# Optional external file preview command. When set, it overrides built-in Chroma
# highlighting. {file} is passed safely as "$1" to /bin/sh.
# file_preview = "bat --color=always --style=numbers --line-range=:500 {file}"

# Popup header art (rendered via Kitty graphics in the top-right corner):
# - "auto" (default): uses Rexie from your local Rex.app on macOS (cached in
#   ~/.cache/rws/rexie.png), or no art on hosts without Rex.app.
# - "none": disables header art and keeps the terminal's ANSI color 4 accent.
# - "~/path/to/art.png": draws a custom PNG and auto-detects a matching accent.
header_image = "auto"

# Optional hex accent override (for example "#89b4fa"). When omitted, rws picks
# a readable accent from header_image, or uses terminal ANSI color 4 when no
# header art is shown.
# accent = "#89b4fa"
```

## Custom coding agents

Add or override any coding agent CLI under `[agents.<name>]`:

```toml
[agents.aider]
command = "aider"
args = ["--yes"]
prompt_flag = "--message"

[agents.claude-fast]
command = "claude"
args = ["--model", "sonnet"]
prompt_flag = "--"
```

- `command`: executable name or path (defaults to the section name).
- `args`: default flags inserted before any `--` extra flags from the CLI.
- `prompt_flag`: flag placed immediately before the prompt string (leave empty
  to pass the prompt as a plain positional argument).

Once defined, pass `--agent aider` or set `agent = "aider"`.

## Custom pane layouts

Built-in layouts are `agent` (agent pane plus a 35% right shell split) and
`file` (`{editor} {file}`). To override a built-in layout or add a new one,
create `~/.config/rws/layouts/<name>.toml`:

```toml
[[pane]]
run = "{agent} {prompt}"
focus = true

[[pane]]
split = "right"
size = 40
run = "npm run dev"

[[pane]]
split = "bottom"
size = 30
```

Available template variables: `{agent}`, `{prompt}`, `{editor}`, `{pr}`,
`{file}`, `{dir}`, `{name}`. Select a custom layout with `--layout <name>`.
