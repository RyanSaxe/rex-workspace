# Building custom popups and tools

All core packages in `rex-workspace` are public so you can build custom Rex
commands, pickers, and dashboards in Go without reimplementing Rex RPCs, fuzzy
matching, Kitty image placement, or Bubble Tea layout math.

```sh
go get github.com/RyanSaxe/rex-workspace@latest
```

## Public packages

- `rex`: Rex server backend (`Backend`, `Sender`, `Detect`, `Snapshot`,
  `SnapshotAll`, `Hosts`, `Whoami`, `Find`, `Label`, `IsNoClientError`,
  `Create`, `CreateTab`, `Tab`, `Show`, `Focus`, `Kill`, `Capture`, `Current`,
  `Exec`, `CopyFiles`, `Send`, `Keymap`, `App`, `Follow`, `Rex.PlaceholderSize`).
- `popup`: Shared Bubble Tea fuzzy popup frame (`Popup`, `Tab`, `Row`,
  `Action`, `Art`, `Screen`, `Tail`, `Match`, `Combine`, `Run`, `New`,
  `Placeholder`, `WaitForSize`, `HasDarkBackground`, `Drain`, `Push`, `Ask`,
  `Do`, `DoThen`, `Notice`, `Say`, `Reload`, `Quit`, `Fg`).
- `pickers`: Built-in Rex popups (`Go`, `Folders`, `Worktrees`, `Sessions`,
  `Agents`, `Files`, `Keys`, `Options`) ready to compose and extend with
  `popup.Combine`.
- `layout`: TOML pane layout loader (`Pane`, `Load`, `Line`, `Quote`) with safe
  shell and ANSI-C control-character quoting and unknown `{placeholder}` checks.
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

The example below opens a floating Rex popup that lists running agents, styles
each row's right-aligned badge via `Row.Tag`, previews each pane's terminal
output, and focuses the chosen pane on `Enter`:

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
				tag := popup.Green.SetString("LIVE")
				if pane.Status == rex.Blocked || pane.Status == rex.Error {
					tag = popup.Red.SetString(pane.Status.String())
				}
				rows = append(rows, popup.Row{
					ID:     pane.ID,
					Title:  pane.Label,
					Detail: pane.Folder,
					Tag:    tag,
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

	if err := popup.Run(p, nil, popup.Placeholder(b)); err != nil {
		os.Exit(1)
	}
}
```

`popup.Placeholder(b)` queries `b.PlaceholderSize()` (`80x24` for `rex.Rex`,
zero for other terminals) so `WaitForSize` avoids a first-frame layout flash
when Rex creates a floating pane.

## Composing and extending built-in popups

Use `popup.Combine` with the `pickers` package to extend `rws`'s built-in tabs
without rebuilding them. Each combined popup keeps its own 0-based tab indices,
row `Data` payloads, preview handlers, and tab-scoped actions:

```go
b := rex.Detect(os.Getenv, "")
base := pickers.Go(b, pickers.Options{}, pickers.TabAgents)
questions := popup.Popup{
	Noun: "questions",
	Tabs: []popup.Tab{{Name: "Questions", Empty: "No pending questions."}},
	Load: loadQuestions,
	Fetch: previewQuestion,
	Actions: questionActions,
}
// Folders, Worktrees, Sessions, Agents (with Ctrl-S inline send), and Questions
combined := popup.Combine(base, questions)
_ = popup.Run(combined, nil, popup.Placeholder(b))
```

You can also compose individual pickers (`pickers.Folders`, `pickers.Worktrees`,
`pickers.Sessions`, `pickers.Agents`, `pickers.Files`, `pickers.Keys`) or append
extra `popup.Action` values to a picker's `Actions` slice before combining.

## Styling, actions, and helpers

- **`Row.Tag`:** Set the text on a `lipgloss.Style` with `.SetString(...)` (for
  example `popup.Green.SetString("LIVE")` or
  `lipgloss.NewStyle().Foreground(lipgloss.Color("5")).SetString("WIP")`).
  An empty style is omitted.
- **Empty-tab icons:** Empty tabs render a green `✓` above `Tab.Empty` by
  default. Set `Tab.EmptyIcon` to customize the glyph, or `Tab.NoEmptyIcon: true`
  to show only `Tab.Empty`.
- **Action keybindings:** Actions run before fuzzy filtering. Avoid binding
  single printable runes (such as `"d"` or `"x"`) in `Action.Key` because they
  shadow typing into the filter; prefer `"enter"`, `"ctrl+*"`, `"alt+*"`, or
  function keys.
- **Multi-tab actions (`Action.RunTab`):** When an action with `Always: true`
  or multiple active tabs needs to know which tab is selected, set
  `Action.RunTab func(tab int, r popup.Row) tea.Cmd` instead of `Action.Run`.
- **Dynamic post-work results (`popup.DoThen`):** When an action computes its
  follow-up message from the work's result, use `popup.DoThen`:

  ```go
  popup.DoThen(func() (tea.Msg, error) {
  	id, err := createItem()
  	if err != nil {
  		return nil, err
  	}
  	return popup.Reload("Created " + id), nil
  })
  ```

- **Terminal polarity (`popup.HasDarkBackground`):** Pass
  `markdown.Options{Dark: popup.HasDarkBackground()}` when rendering Markdown
  details without importing `lipgloss` directly.
- **Header art and stacking:** Pass a non-nil `draw func() popup.Art` to
  `popup.Run` to render Kitty graphics art in the top-right header and sync the
  popup accent color. Use `popup.Push` from an action to stack a drill-down
  popup over the current one (`Esc` returns to the previous popup).
- **Synchronous unit testing (`popup.Drain`):** Test your `popup.Popup`
  without spawning a real terminal by feeding messages into `popup.New` and
  draining commands with `popup.Drain`:

  ```go
  m := popup.New(myPopup, nil)
  m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
  m = popup.Drain(m, m.Init())
  m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
  m = popup.Drain(m, cmd)
  ```

## Responsive narrow-terminal mode

Every `popup.Popup` automatically gets built-in frame keys: `Tab`/`Shift-Tab`
switch tabs, `Ctrl-R` reloads all tabs and header art, `Ctrl-U`/`Ctrl-D` scroll
the preview pane, and `Esc` clears the filter, pops a stacked popup, or quits.

When the terminal is narrower than 80 columns (for example on a phone or in a
narrow split), the frame automatically switches from side-by-side panes to a
single-pane mode:

- The list takes the full width and the footer wraps onto two lines.
- Press `→` (`Right`) to switch to the selected row's details pane; press `←`
  (`Left`) or `Esc` to return to the list.
- By default, narrow detail views show `Row.Detail` and `Row.Title` above a
  divider rule. Provide `Popup.Head func(r popup.Row, details any, w int) []string`
  to customize the detail header lines (shown on both wide and narrow screens
  whenever `Head` returns a non-nil slice).

To target a remote Rex server programmatically instead of the local one,
construct `rex.Rex{Host: "<label>"}` directly.

## Binding a custom popup in `~/.config/rex/init.lua`

`require("rws")` exports `rws.open_float`, `rws.float_of`, and `rws.pick_json`
so you can bind your own Go binary as a floating Rex popup or a native Rex
command-palette picker without duplicating Rex layer boilerplate:

```lua
local rws = require("rws")
rws.setup()

-- 1. Floating TUI popup built with the Go `popup` package.
-- Pressing the same keybind while the float is focused closes it automatically.
rex.action({
  name = "my_agents",
  title = "Open My Agents Popup",
  run = function(ctx)
    local proc = rex.block.call("com.superlogical.terminal", "process", { block_id = ctx.block_id })
    local cwd = proc and ((proc.foreground and proc.foreground.cwd) or proc.cwd) or nil
    local cmd = { "my-agents-popup" }
    if ctx.client_id ~= nil then
      table.insert(cmd, "--client")
      table.insert(cmd, ctx.client_id)
    end
    rws.open_float("my:agents", cmd, cwd)
  end,
})
rex.bind("alt+m", "my_agents")

-- 2. Native Rex command palette backed by `<binary> pick <name> --json`.
rex.action({
  name = "my_palette",
  title = "My Native Picker",
  run = function()
    local items = rws.pick_json("my-tool", "items")
    local chosen = rex.ui.pick({ title = "Items", placeholder = "Filter…", items = items })
    if chosen ~= nil then
      rex.exec({ "my-tool", "open", chosen })
    end
  end,
})
```

### Native command-palette JSON schema (`rex.ui.pick`)

`rws.pick_json(binary, name)` executes `<binary> pick <name> --json` and
decodes a JSON array of items for `rex.ui.pick`. Each object uses the following
fields (matching `rws pick --json`):

| Field | Required | Purpose |
| --- | --- | --- |
| `id` | yes | Value returned by `rex.ui.pick` when selected. |
| `title` | yes | Primary label shown in the palette row. |
| `subtitle` | no | Secondary line under `title` (for example a path or metadata). |
| `icon` | no | Built-in Rex icon name (`"folder"`, `"branch"`, `"terminal"`, `"code"`, `"globe"`, `"clock"`, `"star"`, `"gear"`). |
| `detail` | no | Right-aligned status badge or tag text. |

You may include extra fields on each JSON item (as `rws pick agents --json`
does with `session_id`, `window_id`, and `block_id`) and look them up by
`item.id` in Lua after `rex.ui.pick` returns.
