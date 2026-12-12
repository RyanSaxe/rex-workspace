// Popup dispatch, JSON palette export, and shared formatting helpers for rws pick.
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
	"github.com/mattn/go-isatty"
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
	cfg, err := e.loadConfig()
	if err != nil {
		return err
	}
	p, err := e.buildPopup(b, cfg, name)
	if err != nil {
		return err
	}
	if !e.Interactive || !isatty.IsTerminal(os.Stdin.Fd()) || !isatty.IsTerminal(os.Stdout.Fd()) {
		return fmt.Errorf("rws pick %s requires an interactive terminal (use --json for palette output)", name)
	}
	var draw func() popup.Art
	if !strings.EqualFold(strings.TrimSpace(cfg.HeaderImage), "none") || cfg.Accent != "" {
		draw = func() popup.Art { return e.headerArt(cfg, b.Images()) }
	}
	var placeholder tea.WindowSizeMsg
	if _, ok := b.(rex.Rex); ok {
		placeholder = tea.WindowSizeMsg{Width: 80, Height: 24}
	}
	return popup.Run(p, draw, placeholder)
}

func (e Env) buildPopup(b rex.Backend, cfg Config, name string) (popup.Popup, error) {
	switch name {
	case "go":
		return e.goPopup(b, cfg, goTabFolders), nil
	case "worktrees":
		return e.goPopup(b, cfg, goTabWorktrees), nil
	case "sessions":
		return e.goPopup(b, cfg, goTabSessions), nil
	case "agents":
		return e.goPopup(b, cfg, goTabAgents), nil
	case "files":
		cwd, err := os.Getwd()
		if err != nil {
			return popup.Popup{}, err
		}
		return e.filesPopup(b, cfg, cwd), nil
	case "keys":
		return e.keysPopup(b), nil
	default:
		return popup.Popup{}, fmt.Errorf("unknown popup %q (supported: go, worktrees, sessions, agents, files, keys)", name)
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
	case "go":
		items, err = e.goPickItems(b)
	case "worktrees":
		items, err = e.worktreePickItems(b.Snapshot)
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

func (e Env) goPickItems(b rex.Backend) ([]pickItem, error) {
	cfg, err := e.loadConfig()
	if err != nil {
		return nil, err
	}
	snap, _ := b.Snapshot()
	statuses := snap.Statuses()
	items, err := e.worktreePickItems(func() (rex.Snapshot, error) { return snap, nil })
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		seen[it.ID] = true
	}
	for _, dir := range e.collectFolders(cfg) {
		if seen[dir] {
			continue
		}
		seen[dir] = true
		detail := ""
		if st, ok := statuses[worktree.LabelFor(dir, e.Home)]; ok {
			detail = st.String()
		}
		items = append(items, pickItem{
			ID:       dir,
			Title:    filepath.Base(dir),
			Subtitle: tilde(e.Home, dir),
			Icon:     "folder",
			Detail:   detail,
		})
	}
	return items, nil
}

func (e Env) worktreePickItems(snapshot func() (rex.Snapshot, error)) ([]pickItem, error) {
	wts, err := e.listWorktrees(snapshot)
	if err != nil {
		return nil, err
	}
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
	return items, nil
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
		placeLabel := cmp.Or(p.TabName, p.Label)
		sub := strings.Join(slices.DeleteFunc([]string{placeLabel, tilde(e.Home, p.Folder), p.App}, func(v string) bool { return v == "" }), " · ")
		items = append(items, pickItem{
			ID:        p.Session + "|" + p.ID,
			Title:     cmp.Or(p.Title, placeLabel),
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
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", abs)
	}
	return abs, nil
}
