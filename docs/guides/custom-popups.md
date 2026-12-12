# Building custom popups and tools

All core packages in `rex-workspace` are public so you can build custom Rex
commands, pickers, and dashboards in Go without reimplementing Rex RPCs, fuzzy
matching, Kitty image placement, or Bubble Tea layout math.

```sh
go get github.com/RyanSaxe/rex-workspace@latest
```

## Public packages

- `rex`: Rex server backend (`Detect`, `Snapshot`, `SnapshotAll`, `Hosts`,
  `Whoami`, `Find`, `Label`, `IsNoClientError`, `Create`, `CreateTab`, `Tab`,
  `Show`, `Focus`, `Kill`, `Capture`, `Current`, `Exec`, `CopyFiles`, `Send`,
  `Keymap`, `App`, `Follow`).
- `popup`: Shared Bubble Tea fuzzy popup frame (`Popup`, `Tab`, `Row`,
  `Action`, `Art`, `Screen`, `Tail`, `Match`, `Run`, `New`, `WaitForSize`,
  `Push`, `Ask`, `Do`, `Notice`, `Say`, `Reload`, `Quit`, `Fg`).
- `layout`: TOML pane layout loader (`Pane`, `Load`, `Line`, `Quote`) with safe
  shell and ANSI-C control-character quoting.
- `worktree`: Git worktree lifecycle and pure-Go previews (`MainCheckout`,
  `Dirs`, `Resolve`, `CheckedOut`, `Branch`, `DefaultBranch`, `LastCommit`,
  `Activity`, `LabelFor`, `IsWorktree`, `CopyIgnored`, `CopyRelPaths`,
  `DeleteBranch`, `ListIgnored`, `ListDirty`, `CreateBundle`, `OriginURL`,
  `RepoSlug`, `ListFiles`, `Tree`, `HighlightFile`, `DiscoverRepos`).
- `agents`: Extensible coding-agent specs and trust helpers (`Known`, `Spec`,
  `BuiltinSpecs`, `ResolveSpec`, `AvailableNames`, `CommandForSpec`,
  `PromptArgsForSpec`, `PromptArgs`, `Settings`, `TrustFolder`).
- `kitty`: Kitty graphics protocol Unicode placeholder rendering (`ID`,
  `Terminal`, `Placeholders`).
- `markdown`: Terminal Markdown renderer (`Options`, `Doc`, `Load`) with inline
  Kitty images and optional Mermaid diagram rendering.

## Minimal custom popup example

The example below opens a floating Rex popup that lists running agents, previews
each pane's terminal output, and focuses the chosen pane on `Enter`:

```go
package main

import (
	"os"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	b := rex.Detect(os.Getenv, "")
	p := popup.Popup{
		Noun: "agents",
		Tabs: []popup.Tab{{Name: "Agents", Empty: "No running agents."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			snap, err := b.Snapshot()
			if err != nil {
				return nil, err
			}
			rows := make([]popup.Row, 0, len(snap.Agents()))
			for _, pane := range snap.Agents() {
				rows = append(rows, popup.Row{
					ID:     pane.ID,
					Title:  pane.Label,
					Detail: pane.Folder,
					Data:   pane,
				})
			}
			return rows, nil
		},
		Fetch: func(r popup.Row) (any, error) {
			text, err := b.Capture(r.Data.(rex.Pane))
			if err != nil {
				return "", err
			}
			return popup.Tail(text), nil
		},
		Actions: []popup.Action{
			{
				Key:  "enter",
				Help: "focus",
				Run: func(r popup.Row) tea.Cmd {
					pane := r.Data.(rex.Pane)
					return popup.Do(func() error { return b.Focus(pane) }, popup.Quit)
				},
			},
		},
	}

	var placeholder tea.WindowSizeMsg
	if _, ok := b.(rex.Rex); ok {
		// Rex starts floating popups at 80x24 before sending final dimensions.
		placeholder = tea.WindowSizeMsg{Width: 80, Height: 24}
	}
	if err := popup.Run(p, nil, placeholder); err != nil {
		os.Exit(1)
	}
}
```

Pass a non-nil `draw func() popup.Art` to `popup.Run` to render Kitty graphics
art in the top-right header and sync the popup accent color. Use `popup.Push`
from an action to stack a drill-down popup over the current one (`Esc` returns
to the previous popup).

Every `popup.Popup` automatically gets built-in frame keys: `Tab`/`Shift-Tab`
switch tabs, `Ctrl-R` reloads all tabs and header art, `Ctrl-U`/`Ctrl-D` scroll
the preview pane, `Esc` clears the filter, pops a stacked popup, or quits, and
in narrow views (`< 80` columns) `Right`/`Left` switches between the list and
preview panes. To target a remote Rex server programmatically instead of the
local one, construct `rex.Rex{Host: "<label>"}` directly.
