package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type pickItem struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Detail    string `json:"detail,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	WindowID  string `json:"window_id,omitempty"`
	BlockID   string `json:"block_id,omitempty"`
}

func (e Env) runPick(b rex.Backend, name string, asJSON bool) error {
	if asJSON {
		return e.printPickJSON(b, name)
	}
	p, err := e.buildPopup(b, name)
	if err != nil {
		return err
	}
	var placeholder tea.WindowSizeMsg
	if _, ok := b.(rex.Rex); ok {
		placeholder = tea.WindowSizeMsg{Width: 80, Height: 24}
	}
	return popup.Run(p, nil, placeholder)
}

func (e Env) buildPopup(b rex.Backend, name string) (popup.Popup, error) {
	switch name {
	case "go", "worktrees":
		return e.worktreesPopup(b), nil
	case "sessions":
		return e.sessionsPopup(b), nil
	case "agents":
		return e.agentsPopup(b), nil
	case "keys":
		return e.keysPopup(b), nil
	default:
		return popup.Popup{}, fmt.Errorf("unknown popup %q (supported: go, worktrees, sessions, agents, keys)", name)
	}
}

func (e Env) worktreesPopup(b rex.Backend) popup.Popup {
	return popup.Popup{
		Noun: "worktrees",
		Tabs: []popup.Tab{{Name: "Worktrees", Empty: "No worktrees."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			wts := e.listWorktrees(b.Snapshot)
			rows := make([]popup.Row, len(wts))
			for i, w := range wts {
				detail := w.Project
				if w.Branch != "" && w.Branch != w.Name {
					detail += " · " + w.Branch
				}
				if w.Subject != "" {
					detail += " · " + w.Subject
				}
				r := popup.Row{ID: w.Path, Title: w.Name, Detail: detail, Qualifier: relAge(w.Updated), Data: w}
				if s, ok := rex.ParseStatus(w.State); ok {
					r.Tag = statusTag(s)
				}
				rows[i] = r
			}
			return rows, nil
		},
		Actions: []popup.Action{
			{Key: "enter", Help: "open", Run: func(r popup.Row) tea.Cmd {
				w := r.Data.(worktree.Info)
				return popup.Do(func() error { return e.openPlace(b, w.Path, startOpts{show: true}, true) }, popup.Quit)
			}},
			{Key: "ctrl+x", Help: "remove", Run: func(r popup.Row) tea.Cmd {
				w := r.Data.(worktree.Info)
				return func() tea.Msg {
					if err := e.removeWorktree(b, w.Project+"/"+w.Name, false); err != nil {
						return popup.Reload(err.Error())
					}
					return popup.Reload("removed " + w.Project + "/" + w.Name)
				}
			}},
		},
	}
}

func (e Env) sessionsPopup(b rex.Backend) popup.Popup {
	return popup.Popup{
		Noun: "sessions",
		Tabs: []popup.Tab{{Name: "Sessions", Empty: "No Rex sessions."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			s, err := b.Snapshot()
			if err != nil {
				return nil, err
			}
			statuses := s.Statuses()
			places := s.Places()
			rows := make([]popup.Row, len(places))
			for i, pl := range places {
				detail := ""
				if p, ok := s.Landing(pl); ok {
					detail = tilde(e.Home, p.Folder)
				}
				rows[i] = popup.Row{ID: pl.Label, Title: pl.Label, Detail: detail, Tag: statusTag(statuses[pl.Label]), Data: pl}
			}
			return rows, nil
		},
		Actions: []popup.Action{
			{Key: "enter", Help: "switch", Run: func(r popup.Row) tea.Cmd {
				pl := r.Data.(rex.Place)
				return popup.Do(func() error { return b.Show(pl) }, popup.Quit)
			}},
			{Key: "ctrl+x", Help: "close", Run: func(r popup.Row) tea.Cmd {
				pl := r.Data.(rex.Place)
				return popup.Do(func() error { return b.Kill(pl) }, popup.Reload("closed "+pl.Label))
			}},
		},
	}
}

func (e Env) agentsPopup(b rex.Backend) popup.Popup {
	return popup.Popup{
		Noun: "agents",
		Tabs: []popup.Tab{{Name: "Agents", Empty: "No active agents."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			s, err := b.Snapshot()
			if err != nil {
				return nil, err
			}
			ps := s.Agents()
			slices.SortFunc(ps, func(a, b rex.Pane) int { return b.Updated.Compare(a.Updated) })
			rows := make([]popup.Row, len(ps))
			for i, p := range ps {
				detail := strings.Join(slices.DeleteFunc([]string{p.Label, tilde(e.Home, p.Folder), p.App}, func(v string) bool { return v == "" }), " · ")
				rows[i] = popup.Row{ID: p.ID, Title: cmp.Or(p.Title, p.Label), Detail: detail, Qualifier: relAge(p.Updated), Tag: statusTag(p.Status), Data: p}
			}
			return rows, nil
		},
		Actions: []popup.Action{{Key: "enter", Help: "focus", Run: func(r popup.Row) tea.Cmd {
			p := r.Data.(rex.Pane)
			return popup.Do(func() error { return b.Focus(p) }, popup.Quit)
		}}},
	}
}

func (e Env) keysPopup(b rex.Backend) popup.Popup {
	return popup.Popup{
		Noun: "keys", OneLine: true,
		Tabs: []popup.Tab{{Name: "Keys", Empty: "No Rex key bindings."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			r, ok := b.(rex.Rex)
			if !ok {
				return nil, nil
			}
			bindings, titles, err := r.Keymap()
			if err != nil {
				return nil, err
			}
			return keyRows(bindings, titles), nil
		},
	}
}

func keyRows(bindings []rex.Binding, titles map[string]string) []popup.Row {
	type entry struct{ keys, does, from string }
	entries := make([]entry, 0, len(bindings))
	width := 0
	for _, b := range bindings {
		does := cmp.Or(titles[b.Action], b.Action)
		if b.Action == "client.key.forward" {
			does = "Lua function"
		}
		for _, k := range slices.Sorted(maps.Keys(b.Args)) {
			does += fmt.Sprintf(" %s=%v", k, b.Args[k])
		}
		ks := strings.Join(b.Keys, " ")
		width = max(width, utf8.RuneCountInString(ks))
		entries = append(entries, entry{ks, does, b.Source})
	}
	rows := make([]popup.Row, len(entries))
	for i, k := range entries {
		rows[i] = popup.Row{ID: strconv.Itoa(i), Title: fmt.Sprintf("%-*s  %s", width, k.keys, k.does), Detail: k.from, Tag: popup.Dim.SetString(k.from)}
	}
	return rows
}

func (e Env) printPickJSON(b rex.Backend, name string) error {
	var items []pickItem
	var err error
	switch name {
	case "go", "worktrees":
		items = e.worktreePickItems(b)
	case "agents":
		items, err = e.agentPickItems(b)
	default:
		return fmt.Errorf("--json supports go, worktrees or agents, not %q", name)
	}
	if err != nil {
		return err
	}
	out, err := json.Marshal(items)
	if err != nil {
		return err
	}
	fmt.Println(string(out))
	return nil
}

func (e Env) worktreePickItems(b rex.Backend) []pickItem {
	wts := e.listWorktrees(b.Snapshot)
	items := make([]pickItem, 0, len(wts))
	for _, w := range wts {
		items = append(items, pickItem{
			ID:       w.Path,
			Title:    w.Project + "/" + w.Name,
			Subtitle: tilde(e.Home, w.Path),
			Icon:     "branch",
			Detail:   w.State,
		})
	}
	return items
}

func (e Env) agentPickItems(b rex.Backend) ([]pickItem, error) {
	s, err := b.Snapshot()
	if err != nil {
		return nil, err
	}
	ps := s.Agents()
	slices.SortFunc(ps, func(a, b rex.Pane) int {
		return cmp.Or(cmp.Compare(a.Status, b.Status), b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID))
	})
	items := make([]pickItem, 0, len(ps))
	for _, p := range ps {
		sub := strings.Join(slices.DeleteFunc([]string{p.Label, tilde(e.Home, p.Folder), p.App}, func(v string) bool { return v == "" }), " · ")
		items = append(items, pickItem{
			ID:        p.Session + "|" + p.ID,
			Title:     cmp.Or(p.Title, p.Label),
			Subtitle:  sub,
			Icon:      "terminal",
			Detail:    p.Status.String(),
			SessionID: p.Session,
			WindowID:  p.Tab,
			BlockID:   p.ID,
		})
	}
	return items, nil
}

func statusTag(s rex.Status) lipgloss.Style {
	return map[rex.Status]lipgloss.Style{
		rex.Blocked: popup.Red, rex.Error: popup.Red, rex.Done: popup.Green,
		rex.Working: popup.Fg("5"), rex.Idle: popup.Dim, rex.Open: popup.Accent,
	}[s].SetString(s.String())
}

func tilde(home, p string) string {
	if home != "" && (p == home || strings.HasPrefix(p, home+"/")) {
		return "~" + p[len(home):]
	}
	return p
}

func relAge(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func absDir(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err != nil {
		return "", err
	}
	return abs, nil
}
