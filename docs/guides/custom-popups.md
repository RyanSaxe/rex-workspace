# Building custom popups and tools

Every core package in `rex-workspace` is public so you can compose custom Rex
commands, pickers, and dashboards in Go without reimplementing Rex RPCs, fuzzy
matching, or Bubble Tea layout math.

```sh
go get github.com/RyanSaxe/rex-workspace@latest
```

## Packages

- `rex`: Rex server backend (`Detect`, `Snapshot`, `SnapshotAll`, `Hosts`,
  `Whoami`, `Create`, `CreateTab`, `Tab`, `Show`, `Focus`, `Kill`, `Capture`,
  `Exec`, `CopyFiles`, `Send`, `Keymap`, `Watch`).
- `popup`: Shared Bubble Tea fuzzy popup frame (`Popup`, `Tab`, `Row`,
  `Action`, `Art`, `Screen`, `Tail`, `Run`, `Push`, `Ask`, `Do`, `Reload`,
  `Quit`).
- `layout`: TOML pane layout loader (`Load`, `Line`) with safe shell quoting.
- `worktree`: Git worktree lifecycle (`MainCheckout`, `Dirs`, `Resolve`,
  `CopyIgnored`, `DeleteBranch`, `ListFiles`, `Tree`, `HighlightFile`,
  `DiscoverRepos`).
- `agents`: Extensible agent specs (`BuiltinSpecs`, `ResolveSpec`,
  `CommandForSpec`, `PromptArgsForSpec`, `Settings`, `TrustFolder`).
- `kitty`: Kitty graphics protocol Unicode placeholder rendering.
- `markdown`: Terminal Markdown renderer with inline Kitty images and Mermaid
  support.

## Minimal custom popup example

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
			var rows []popup.Row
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
		placeholder = tea.WindowSizeMsg{Width: 80, Height: 24}
	}
	if err := popup.Run(p, nil, placeholder); err != nil {
		os.Exit(1)
	}
}
```
