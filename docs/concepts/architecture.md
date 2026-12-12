# Architecture

`rex-workspace` manages git worktrees, coding-agent sessions, and fuzzy popups
across local and remote Rex servers without maintaining a daemon or local state
database.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/architecture-dark.svg">
  <img alt="rex-workspace architecture showing the rws CLI, Rex Lua module, and custom Go tools built on public Go packages that talk directly to local Rex servers, remote Rex hosts, git repositories, and optional GitHub CLI without a local state database." src="../assets/architecture-light.svg">
</picture>

## Sources of truth instead of a state database

Every piece of state stays in the system that already owns it:

- **Worktrees and branches** live in git (`~/worktrees/<repo>/<name>` locally
  and on remote hosts).
- **Live sessions, tabs, and agent statuses** live in each Rex server.
- **Pull-request merge state** lives in GitHub (queried via `gh` when
  available).

Because `rws` keeps no SQLite file or background daemon, closing a tab in Rex,
removing a worktree with `git`, or merging a PR on GitHub never leaves stale
metadata behind.

## Places and deterministic labels

`rws` connects a folder on disk to its terminals in Rex through a deterministic
label computed by `rex.Label` (and symlink-normalized by `worktree.LabelFor`):

- A folder directly under `$HOME` (or at `/`) uses its basename (for example
  `dotfiles`).
- Deeper folders use `PARENT/FOLDER` (for example `Projects/rex-workspace`).
- Worktrees at `~/worktrees/<repo>/<name>` naturally produce `<repo>/<name>`.
- Dots and colons become underscores so Rex labels remain predictable.

When `open_as = "tab"` (the default), a worktree opens as a named tab
(`<repo>/<name>`) inside the main checkout's Rex session. Unnamed tabs or tabs
without a slash belong to the session's main place, while a tab whose name has
one slash (`PROJECT/NAME`) forms its own place. Closing a worktree place closes
only its named tabs unless it is the sole place in the session.

## Single-call Rex snapshots

Querying sessions, tabs, panes, working directories, titles, and OSC 7501
`program_status` records one CLI call at a time would be slow and racy. Instead,
`rex.Rex.Snapshot` pipes an embedded Lua script (`rex/snapshot.lua`) into a
single `rex --autostart=false do -` call. The server attaches to each session
once and returns one JSON document describing every session and terminal pane.

Across multiple hosts, `rex.SnapshotAll` runs `Snapshot` concurrently for local
and every host label from `rex hosts --json`, tagging each `Session` and `Pane`
with its host. If one remote host is unreachable while others succeed, the
remaining hosts still return results.

Every `rex` invocation passes `--autostart=false` so read and orchestration
commands never silently spawn an unintended local server. Remote calls strip
local `REX_SESSION`, `REX_BLOCK`, and `REX_WINDOW` environment variables so a
command run inside a local pane never mis-targets a remote host.

## Multi-host provisioning and messaging over Rex

Remote worktrees use Rex's own `-S <host>` transport rather than requiring SSH
keys or `rsync`:

1. **Cached clones with bundle fallback:** `rws new --host <label>` keeps one
   shared clone per repository at `~/.local/share/rws/repos/<owner>/<repo>` on
   the remote host and fetches into it on reuse. When the remote cannot reach
   `origin` (or the repository is local-only), `rws` builds a local `git bundle`,
   transfers it over Rex, and clones or fetches from the bundle.
2. **Command execution (`rex.Rex.Exec`):** Runs a transient `--keep-open
   --shell=none` session on the remote host, waits for block completion, and
   decodes base64-framed stdout, stderr, and exit status from the captured
   output before killing the transient session.
3. **File transfer (`rex.Rex.CopyFiles`):** Packs local git-ignored files (and
   dirty files under `--sync dirty`) into a gzipped tar archive and streams
   base64 lines over `rex -S <host> send` stdin into a transient remote session
   that extracts into the worktree. Secret file contents (like `.env`) never
   appear in local or remote process argv.
4. **Agent delivery and idle waiting (`rex.Rex.Send`):** Sends text with
   `rex send` followed by `rex send-key enter`. With `--wait-idle`, `rws` checks
   `rex block call program_status` first and, if the agent is still `working`,
   streams `rex events -s <session> --json` until the block reports `idle`,
   `done`, `blocked`, `error`, or closes (or until `--timeout` expires).

## Pure-Go previews and theme-following popups

`rws` avoids runtime dependencies on `fd`, `bat`, `tree`, `delta`, or `rsync`:

- `worktree` implements file listing (`git ls-files` with a `filepath.WalkDir`
  fallback outside git repos), directory trees, ignored-file copying, and
  Chroma syntax highlighting in Go.
- Chroma defaults to the `terminal16` formatter with the `ansi` style, and
  `popup` uses ANSI color slots (`1`-`8`), so popups and file previews follow
  the active Rex light or dark theme automatically.
- When `header_image` is shown (for example Rexie extracted from `Rex.app` on
  macOS), `rws` crops transparent margins, sends the PNG via Kitty graphics
  Unicode placeholders (`kitty`), and snaps the image's dominant OKLab hue to
  the nearest non-red ANSI theme slot (`2`-`6`) unless `accent` is set
  explicitly.
- Because Rex opens floating popups at `80x24` before sending the final window
  dimensions, `popup.Run` accepts a placeholder `tea.WindowSizeMsg{Width: 80,
  Height: 24}` so `popup.WaitForSize` loads rows in the background and skips a
  first-frame layout flash.

## Public library boundary and embedded assets

All domain logic lives in exported Go packages (`rex`, `popup`, `layout`,
`worktree`, `agents`, `kitty`, `markdown`) while `rws`-specific command wiring,
config loading, and default popups stay in `internal/cli`. External tools can
import the same packages to build custom pickers or workflows without forking
the CLI.

`lua/rws.lua` and `skills/rws/SKILL.md` live at the repository root and are
embedded directly into the `rws` binary via `embed.go`, so `rws init` always
installs the exact version shipped with the binary.
