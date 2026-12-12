# AGENTS.md

## Vision

`rex-workspace` is the reusable workspace layer for Rex: a Go library and
standalone `rws` CLI for git worktrees, pane layouts, coding-agent launchers,
fuzzy terminal popups, and multi-host Rex orchestration. Every feature should
work cleanly out of the box for any Rex user with no hidden dotfiles, no
personal conventions, and no third-party CLI tools beyond `rex`, `git`, and
optional `gh`.

## Non-goals

- Do not add personal workflow tools (status bars, note vaults, PR inboxes,
  window managers, hardcoded mascots, or personal folder paths). Consumers build
  those by importing the exported Go packages.
- Do not require extra CLI tools (`fd`, `bat`, `tree`, `delta`, `rsync`) at
  runtime. Built-in behavior must stay pure Go plus `rex`, `git`, and optional
  `gh` (for `rws pr` and GitHub squash-merge branch checks). Optional external
  previewers are opt-in via `file_preview` in `config.toml`.
- Do not force Rex keybindings in `lua/rws.lua`. Register named commands and
  bind keys only when the caller passes `opts.keybinds`.
- Do not add a Nix flake or per-ecosystem meta-wrapper to this repository.
  Releases ship via GoReleaser (GitHub Releases) and `go install`.

## Architectural invariants

- **One snapshot per read:** Query Rex state through a single `rex.Snapshot`
  call (via `rex/snapshot.lua`) rather than fanning out per-session or per-pane
  subprocess calls. Across hosts, use `rex.SnapshotAll`.
- **No shadow state database:** Worktree state lives in git, live session/agent
  state lives in Rex, and pull-request merge state lives in GitHub. Do not
  introduce a local state file or daemon that can drift from those sources.
- **Public package boundary:** Keep `rex`, `popup`, `layout`, `worktree`,
  `agents`, `kitty`, and `markdown` clean and composable for external Go
  consumers. Keep `rws`-specific CLI wiring in `internal/cli`.
- **Single-source embedded assets:** `lua/rws.lua` and `skills/rws/SKILL.md`
  live at the repository root and are embedded into the `rws` binary via
  `embed.go` so `rws init` never drifts from the checked-in files.
- **Theme-following defaults:** Popups and Chroma file previews default to the
  terminal's 16 ANSI colors (`terminal16` / `ansi`) so they follow the active
  Rex theme automatically.

## Rex runtime quirks

- **Initial float size:** Rex starts a floating popup at 80x24 before sending
  the real dimensions. `rex.Rex.PlaceholderSize()` reports `(80, 24)`, so pass
  `popup.Placeholder(b)` to `popup.Run` for `WaitForSize` to avoid a
  first-frame layout flash.
- **Session detection:** Rex 0.1.0-preview.23+ sets `REX_BLOCK` without
  `REX_SESSION`. Always resolve the session via `rex session inspect` when
  `REX_SESSION` is empty.
- **Server targeting:** Pass `--autostart=false` on every `rex` invocation so
  `rws` never silently spawns an unintended background server, and place
  `-S <host>` immediately after `--autostart=false`.
- **Host listing:** `rex hosts --json` (not `rex hosts list --json`) returns
  `{"home": ..., "hosts": [...]}`.
- **Agent delivery:** `rex send` does not guarantee `--submit` on all preview
  builds; send text with `rex send -s S -b B -- TEXT` followed by
  `rex send-key -s S -b B enter`. `rex wait` waits for block exit, not agent
  idle, so `--wait-idle` checks `rex block call -s S -b B program_status` and
  then streams `rex events -s S --json` for `program_status` events.
- **Remote file transfer:** Stream base64-encoded gzipped tar archives over
  `rex -S HOST send` stdin into a transient remote session rather than relying
  on `ssh`, `rsync`, or unreleased `rex cp` subcommands.
- **Remote worktree layout:** Remote clones live under
  `~/.local/share/rws/repos/<owner>/<repo>` and remote worktrees under
  `~/worktrees/<repo>/<name>`. `rws rm --host` removes only the worktree and
  branch; `rws gc --host` prunes unused cached clones.

## Verification

Run before committing or tagging:

```sh
prek run --all-files
go test -race ./...
```

Test behavior through exported APIs and `internal/cli.Run` using real temporary
git repositories and fake `rex` shims on `PATH`. Do not mock away git.

## Dependencies and releases

- Keep `go.mod` minimal and run `go mod tidy` after changing imports.
- Releases are tagged with semantic versions (`vX.Y.Z`) on `main`; pushing a tag
  triggers `.github/workflows/release.yml` via GoReleaser.
