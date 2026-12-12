// Default 4-tab Go popup (Folders, Worktrees, Sessions, Agents) with async
// git/tree/terminal previews and Ctrl-F file drill-down.
package cli

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	goTabFolders = iota
	goTabWorktrees
	goTabSessions
	goTabAgents
)

type goRowData struct {
	tab   int
	dir   string
	wt    *worktree.Info
	place *rex.Place
	pane  *rex.Pane
}

func (e Env) goPopup(b rex.Backend, cfg Config, startTab int) popup.Popup {
	return popup.Popup{
		Noun:  "places",
		Start: startTab,
		Tabs: []popup.Tab{
			{Name: "Folders", Empty: "No repositories or bookmarks found."},
			{Name: "Worktrees", Empty: "No worktrees."},
			{Name: "Sessions", Empty: "No Rex sessions."},
			{Name: "Agents", Empty: "No active agents."},
		},
		Load: func(tab int, _ func([]popup.Row)) ([]popup.Row, error) {
			return e.loadGoTab(b, cfg, tab)
		},
		Fetch: func(r popup.Row) (any, error) {
			return e.fetchGoPreview(b, r)
		},
		Actions: e.goActions(b, cfg),
	}
}

func (e Env) loadGoTab(b rex.Backend, cfg Config, tab int) ([]popup.Row, error) {
	switch tab {
	case goTabFolders:
		return e.loadFolderRows(b, cfg)
	case goTabWorktrees:
		return e.loadWorktreeRows(b)
	case goTabSessions:
		return e.loadSessionRows(b)
	case goTabAgents:
		return e.loadAgentRows(b)
	default:
		return nil, nil
	}
}

func (e Env) loadFolderRows(b rex.Backend, cfg Config) ([]popup.Row, error) {
	snap, _ := b.Snapshot()
	statuses := snap.Statuses()
	dirs := e.collectFolders(cfg)
	rows := make([]popup.Row, 0, len(dirs))
	for _, dir := range dirs {
		label := worktree.LabelFor(dir, e.Home)
		branch := worktree.Branch(dir)
		detail := tilde(e.Home, dir)
		if branch != "" {
			detail += " · " + branch
		}
		r := popup.Row{
			ID:        "folder:" + dir,
			Title:     filepath.Base(dir),
			Detail:    detail,
			Qualifier: relAge(worktree.Activity(dir)),
			Data:      goRowData{tab: goTabFolders, dir: dir},
		}
		if st, ok := statuses[label]; ok {
			r.Tag = statusTag(st)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func (e Env) collectFolders(cfg Config) []string {
	seen := map[string]bool{}
	var out []string
	add := func(dir string) {
		if dir == "" || seen[dir] {
			return
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	for _, b := range e.bookmarks(cfg) {
		add(b)
	}
	for _, repo := range worktree.DiscoverRepos(e.scanRoots(cfg)) {
		add(repo)
	}
	return out
}

func (e Env) loadWorktreeRows(b rex.Backend) ([]popup.Row, error) {
	wts, err := e.listWorktrees(b.Snapshot)
	if err != nil {
		return nil, err
	}
	rows := make([]popup.Row, len(wts))
	for i := range wts {
		w := wts[i]
		detail := w.Project
		if w.Branch != "" && w.Branch != w.Name {
			detail += " · " + w.Branch
		}
		if w.Subject != "" {
			detail += " · " + w.Subject
		}
		r := popup.Row{
			ID:        "wt:" + w.Path,
			Title:     w.Name,
			Detail:    detail,
			Qualifier: relAge(w.Updated),
			Data:      goRowData{tab: goTabWorktrees, dir: w.Path, wt: &w},
		}
		if s, ok := rex.ParseStatus(w.State); ok {
			r.Tag = statusTag(s)
		}
		rows[i] = r
	}
	return rows, nil
}

func (e Env) loadSessionRows(b rex.Backend) ([]popup.Row, error) {
	s, err := b.Snapshot()
	if err != nil {
		return nil, err
	}
	statuses := s.Statuses()
	places := s.Places()
	rows := make([]popup.Row, len(places))
	for i := range places {
		pl := places[i]
		var dir string
		var landing *rex.Pane
		if p, ok := s.Landing(pl); ok {
			dir = p.Folder
			landing = &p
		}
		rows[i] = popup.Row{
			ID:     "session:" + pl.Label,
			Title:  pl.Label,
			Detail: tilde(e.Home, dir),
			Tag:    statusTag(statuses[pl.Label]),
			Data:   goRowData{tab: goTabSessions, dir: dir, place: &pl, pane: landing},
		}
	}
	return rows, nil
}

func (e Env) loadAgentRows(b rex.Backend) ([]popup.Row, error) {
	s, err := b.Snapshot()
	if err != nil {
		return nil, err
	}
	ps := s.Agents()
	slices.SortFunc(ps, func(a, b rex.Pane) int {
		return cmp.Or(cmp.Compare(a.Status, b.Status), b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID))
	})
	rows := make([]popup.Row, len(ps))
	for i := range ps {
		p := ps[i]
		placeLabel := cmp.Or(p.TabName, p.Label)
		parts := slices.DeleteFunc([]string{placeLabel, tilde(e.Home, p.Folder), p.App}, func(v string) bool { return v == "" })
		rows[i] = popup.Row{
			ID:        "agent:" + p.ID,
			Title:     cmp.Or(p.Title, placeLabel),
			Detail:    strings.Join(parts, " · "),
			Qualifier: relAge(p.Updated),
			Tag:       statusTag(p.Status),
			Data:      goRowData{tab: goTabAgents, dir: p.Folder, pane: &p},
		}
	}
	return rows, nil
}

func (e Env) fetchGoPreview(b rex.Backend, r popup.Row) (any, error) {
	d, ok := r.Data.(goRowData)
	if !ok {
		return "", nil
	}
	if screen, ok := e.captureGoPane(b, d); ok {
		return screen, nil
	}
	if d.dir == "" {
		return "", nil
	}
	return folderPreview(d.dir), nil
}

func (e Env) captureGoPane(b rex.Backend, d goRowData) (popup.Screen, bool) {
	pane := e.resolveGoPane(b, d)
	if pane == nil {
		return "", false
	}
	text, err := b.Capture(*pane)
	if err != nil || strings.TrimSpace(text) == "" {
		return "", false
	}
	return popup.Tail(text), true
}

func (e Env) resolveGoPane(b rex.Backend, d goRowData) *rex.Pane {
	if d.pane != nil {
		return d.pane
	}
	if d.tab != goTabWorktrees || d.wt == nil {
		return nil
	}
	snap, err := b.Snapshot()
	if err != nil {
		return nil
	}
	pl, ok := snap.Find(worktree.LabelFor(d.wt.Path, e.Home))
	if !ok {
		return nil
	}
	pane, ok := snap.Landing(pl)
	if !ok {
		return nil
	}
	return &pane
}

func folderPreview(dir string) string {
	var sections []string
	if summary := gitSummary(dir); summary != "" {
		sections = append(sections, summary)
	}
	if tree := worktree.Tree(dir, 2, 25); tree != "" {
		sections = append(sections, tree)
	}
	return strings.Join(sections, "\n\n")
}

func gitSummary(dir string) string {
	branch := worktree.Branch(dir)
	if branch == "" {
		return ""
	}
	var lines []string
	lines = append(lines, popup.Bold.Render("branch: ")+popup.Accent.Render(branch))
	if status, err := worktree.Git(dir, "status", "--short"); err == nil && status != "" {
		stLines := strings.Split(status, "\n")
		if len(stLines) > 8 {
			stLines = append(stLines[:8], fmt.Sprintf("... (+%d more)", len(stLines)-8))
		}
		lines = append(lines, strings.Join(stLines, "\n"))
	}
	if logOut, err := worktree.Git(dir, "log", "-n", "5", "--oneline"); err == nil && logOut != "" {
		lines = append(lines, popup.Dim.Render(logOut))
	}
	return strings.Join(lines, "\n")
}

func (e Env) goActions(b rex.Backend, cfg Config) []popup.Action {
	hasFolder := func(tab int, r popup.Row) bool {
		if tab == goTabAgents {
			return false
		}
		d, ok := r.Data.(goRowData)
		return ok && d.dir != ""
	}
	onTab := func(want int) func(int, popup.Row) bool {
		return func(tab int, _ popup.Row) bool { return tab == want }
	}
	return []popup.Action{
		{Key: "enter", Help: "go", Run: func(r popup.Row) tea.Cmd { return e.goOpenAction(b, r) }},
		{Key: "ctrl+f", Help: "files", When: hasFolder, Run: func(r popup.Row) tea.Cmd {
			d := r.Data.(goRowData)
			return popup.Push(e.filesPopup(b, cfg, d.dir))
		}},
		{Key: "ctrl+g", Help: "diff", When: hasFolder, Run: func(r popup.Row) tea.Cmd { return e.goDiffAction(b, r) }},
		{Key: "ctrl+x", Help: "remove", When: onTab(goTabWorktrees), Run: func(r popup.Row) tea.Cmd { return e.goCloseAction(b, r) }},
		{Key: "ctrl+x", Help: "close", When: onTab(goTabSessions), Run: func(r popup.Row) tea.Cmd { return e.goCloseAction(b, r) }},
	}
}

func (e Env) goOpenAction(b rex.Backend, r popup.Row) tea.Cmd {
	d := r.Data.(goRowData)
	switch d.tab {
	case goTabSessions:
		return popup.Do(func() error { return b.Show(*d.place) }, popup.Quit)
	case goTabAgents:
		return popup.Do(func() error { return b.Focus(*d.pane) }, popup.Quit)
	default:
		return popup.Do(func() error { return e.openPlace(b, d.dir, startOpts{show: true}) }, popup.Quit)
	}
}

func (e Env) goDiffAction(b rex.Backend, r popup.Row) tea.Cmd {
	d := r.Data.(goRowData)
	// Uses git's configured pager (core.pager / GIT_PAGER) with LESS=RX so short
	// diffs stay open instead of quitting immediately under default LESS=FRX.
	cmd := []string{"env", "LESS=RX", "git", "-C", d.dir, "diff"}
	if d.wt != nil {
		if base := worktree.DefaultBranch(d.dir); base != "" {
			cmd = []string{"env", "LESS=RX", "git", "-C", d.dir, "diff", base + "...HEAD"}
		}
	}
	return popup.Do(func() error { return e.runInTab(b, d.dir, cmd) }, popup.Quit)
}

func (e Env) goCloseAction(b rex.Backend, r popup.Row) tea.Cmd {
	d := r.Data.(goRowData)
	if d.tab == goTabSessions && d.place != nil {
		pl := *d.place
		return popup.Do(func() error { return b.Kill(pl) }, popup.Reload("closed "+pl.Label))
	}
	if d.tab == goTabWorktrees && d.wt != nil {
		name := d.wt.Project + "/" + d.wt.Name
		return func() tea.Msg {
			if err := e.removeWorktree(b, name, false); err != nil {
				return popup.Reload(err.Error())
			}
			return popup.Reload("removed " + name)
		}
	}
	return nil
}
