// Package pickers exports rws's built-in Rex popups (Folders, Worktrees,
// Sessions, Agents, Files, Keys, and the combined Go popup) so custom Go
// wrappers can reuse and extend them with popup.Combine.
package pickers

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/RyanSaxe/rex-workspace/layout"
	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Tab indices inside the default Go popup.
const (
	TabFolders = iota
	TabWorktrees
	TabSessions
	TabAgents
)

// Options configures the built-in pickers. A zero Options works out of the box
// using the user's home directory, ~/worktrees, and default Rex tab/session
// actions.
type Options struct {
	Home           string
	WorktreeRoot   string
	ScanRoots      []string
	Bookmarks      []string
	SyntaxTheme    string
	FilePreview    string
	Editor         string
	ListWorktrees  func(snapshot func() (rex.Snapshot, error)) ([]worktree.Info, error)
	Open           func(dir string) error
	OpenFile       func(dir, path string) error
	Diff           func(dir string, wt *worktree.Info) error
	RemoveWorktree func(wt worktree.Info) error
}

func (o Options) home() string {
	if o.Home != "" {
		return o.Home
	}
	h, _ := os.UserHomeDir()
	return h
}

func (o Options) worktreeRoot() string {
	if o.WorktreeRoot != "" {
		return o.WorktreeRoot
	}
	return filepath.Join(o.home(), "worktrees")
}

func (o Options) syntaxTheme() string {
	return cmp.Or(o.SyntaxTheme, "terminal16")
}

func (o Options) editor() string {
	return cmp.Or(o.Editor, os.Getenv("EDITOR"), "nvim")
}

// Go returns the default 4-tab popup (Folders, Worktrees, Sessions, Agents)
// composed via popup.Combine, opening on startTab.
func Go(b rex.Backend, opts Options, startTab int) popup.Popup {
	p := popup.Combine(
		Folders(b, opts),
		Worktrees(b, opts),
		Sessions(b, opts),
		Agents(b, opts),
	)
	p.Noun = "places"
	p.Start = startTab
	return p
}

// Folders returns a single-tab popup listing bookmarked and discovered git
// repositories with git/tree previews and open, files, and diff actions.
func Folders(b rex.Backend, opts Options) popup.Popup {
	return popup.Popup{
		Noun: "folders",
		Tabs: []popup.Tab{{Name: "Folders", Empty: "No repositories or bookmarks found."}},
		Load: func(int, func([]popup.Row)) ([]popup.Row, error) {
			return loadFolderRows(b, opts)
		},
		Fetch: func(r popup.Row) (any, error) {
			dir, _ := r.Data.(string)
			return folderPreview(dir), nil
		},
		Actions: []popup.Action{
			{Key: "enter", Help: "go", Run: func(r popup.Row) tea.Cmd {
				dir, _ := r.Data.(string)
				return popup.Do(func() error { return openDir(b, opts, dir) }, popup.Quit)
			}},
			filesDrillAction(b, opts, func(r popup.Row) string { d, _ := r.Data.(string); return d }),
			diffAction(b, opts, func(r popup.Row) (string, *worktree.Info) { d, _ := r.Data.(string); return d, nil }),
		},
	}
}

// Worktrees returns a single-tab popup listing git worktrees with live pane or
// git previews and open, files, diff, and remove actions.
func Worktrees(b rex.Backend, opts Options) popup.Popup {
	return popup.Popup{
		Noun: "worktrees",
		Tabs: []popup.Tab{{Name: "Worktrees", Empty: "No worktrees."}},
		Load: func(int, func([]popup.Row)) ([]popup.Row, error) {
			return loadWorktreeRows(b, opts)
		},
		Fetch: func(r popup.Row) (any, error) {
			wt, ok := r.Data.(worktree.Info)
			if !ok {
				return "", nil
			}
			if screen, captured := captureWorktreePane(b, opts.home(), wt.Path); captured {
				return screen, nil
			}
			return folderPreview(wt.Path), nil
		},
		Actions: []popup.Action{
			{Key: "enter", Help: "go", Run: func(r popup.Row) tea.Cmd {
				wt := r.Data.(worktree.Info)
				return popup.Do(func() error { return openDir(b, opts, wt.Path) }, popup.Quit)
			}},
			filesDrillAction(b, opts, func(r popup.Row) string { return r.Data.(worktree.Info).Path }),
			diffAction(b, opts, func(r popup.Row) (string, *worktree.Info) {
				wt := r.Data.(worktree.Info)
				return wt.Path, &wt
			}),
			{Key: "ctrl+x", Help: "remove", Run: func(r popup.Row) tea.Cmd {
				wt := r.Data.(worktree.Info)
				return removeWorktreeCmd(b, opts, wt)
			}},
		},
	}
}

type sessionRowData struct {
	place rex.Place
	pane  *rex.Pane
	dir   string
}

// Sessions returns a single-tab popup listing open Rex sessions/places with
// live pane previews and jump, files, diff, and close actions.
func Sessions(b rex.Backend, opts Options) popup.Popup {
	return popup.Popup{
		Noun: "sessions",
		Tabs: []popup.Tab{{Name: "Sessions", Empty: "No Rex sessions."}},
		Load: func(int, func([]popup.Row)) ([]popup.Row, error) {
			return loadSessionRows(b, opts.home())
		},
		Fetch: func(r popup.Row) (any, error) {
			d, ok := r.Data.(sessionRowData)
			if !ok {
				return "", nil
			}
			if d.pane != nil {
				if screen, captured := capturePane(b, *d.pane); captured {
					return screen, nil
				}
			}
			return folderPreview(d.dir), nil
		},
		Actions: []popup.Action{
			{Key: "enter", Help: "go", Run: func(r popup.Row) tea.Cmd {
				d := r.Data.(sessionRowData)
				return popup.Do(func() error { return b.Show(d.place) }, popup.Quit)
			}},
			filesDrillAction(b, opts, func(r popup.Row) string { return r.Data.(sessionRowData).dir }),
			diffAction(b, opts, func(r popup.Row) (string, *worktree.Info) { return r.Data.(sessionRowData).dir, nil }),
			{Key: "ctrl+x", Help: "close", Run: func(r popup.Row) tea.Cmd {
				pl := r.Data.(sessionRowData).place
				return popup.Do(func() error { return b.Kill(pl) }, popup.Reload("closed "+pl.Label))
			}},
		},
	}
}

// Agents returns a single-tab popup listing running agents across Rex with
// live terminal tail previews, Enter to focus, and Ctrl-S inline send when
// the backend implements rex.Sender.
func Agents(b rex.Backend, opts Options) popup.Popup {
	actions := []popup.Action{
		{Key: "enter", Help: "go", Run: func(r popup.Row) tea.Cmd {
			pane := r.Data.(rex.Pane)
			return popup.Do(func() error { return b.Focus(pane) }, popup.Quit)
		}},
	}
	if sender, ok := b.(rex.Sender); ok {
		actions = append(actions, agentSendAction(sender))
	}
	return popup.Popup{
		Noun: "agents",
		Tabs: []popup.Tab{{Name: "Agents", Empty: "No active agents."}},
		Load: func(int, func([]popup.Row)) ([]popup.Row, error) {
			return loadAgentRows(b, opts.home())
		},
		Fetch: func(r popup.Row) (any, error) {
			pane, ok := r.Data.(rex.Pane)
			if !ok {
				return "", nil
			}
			if screen, captured := capturePane(b, pane); captured {
				return screen, nil
			}
			return folderPreview(pane.Folder), nil
		},
		Actions: actions,
	}
}

func agentSendAction(sender rex.Sender) popup.Action {
	return popup.Action{
		Key:  "ctrl+s",
		Help: "send",
		Run: func(r popup.Row) tea.Cmd {
			pane := r.Data.(rex.Pane)
			label := cmp.Or(pane.Title, pane.TabName, pane.Label, pane.ID)
			return popup.Ask("send to "+label+":", func(text string) tea.Cmd {
				if strings.TrimSpace(text) == "" {
					return nil
				}
				return popup.Do(func() error {
					return sender.Send(pane, text, false, 0)
				}, popup.Reload("sent to "+label))
			})
		},
	}
}

func loadFolderRows(b rex.Backend, opts Options) ([]popup.Row, error) {
	home := opts.home()
	snap, _ := b.Snapshot()
	statuses := snap.Statuses()
	dirs := collectFolders(opts)
	rows := make([]popup.Row, 0, len(dirs))
	for _, dir := range dirs {
		label := worktree.LabelFor(dir, home)
		detail := tilde(home, dir)
		if branch := worktree.Branch(dir); branch != "" {
			detail += " · " + branch
		}
		r := popup.Row{
			ID:        "folder:" + dir,
			Title:     filepath.Base(dir),
			Detail:    detail,
			Qualifier: relAge(worktree.Activity(dir)),
			Data:      dir,
		}
		if st, ok := statuses[label]; ok {
			r.Tag = statusTag(st)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func collectFolders(opts Options) []string {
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
	for _, bm := range opts.Bookmarks {
		add(bm)
	}
	for _, repo := range worktree.DiscoverRepos(opts.ScanRoots) {
		add(repo)
	}
	return out
}

func loadWorktreeRows(b rex.Backend, opts Options) ([]popup.Row, error) {
	wts, err := listWorktrees(b, opts)
	if err != nil {
		return nil, err
	}
	rows := make([]popup.Row, len(wts))
	for i, w := range wts {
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
			Data:      w,
		}
		if s, ok := rex.ParseStatus(w.State); ok {
			r.Tag = statusTag(s)
		}
		rows[i] = r
	}
	return rows, nil
}

func listWorktrees(b rex.Backend, opts Options) ([]worktree.Info, error) {
	if opts.ListWorktrees != nil {
		return opts.ListWorktrees(b.Snapshot)
	}
	home := opts.home()
	wts := worktree.Dirs(opts.worktreeRoot(), "")
	snap, _ := b.Snapshot()
	states := snap.Statuses()
	for i := range wts {
		if s, ok := states[worktree.LabelFor(wts[i].Path, home)]; ok {
			wts[i].State = s.String()
		}
		wts[i].Updated, wts[i].Subject = worktree.LastCommit(wts[i].Path)
	}
	worktree.Sort(wts, "")
	return wts, nil
}

func loadSessionRows(b rex.Backend, home string) ([]popup.Row, error) {
	snap, err := b.Snapshot()
	if err != nil {
		return nil, err
	}
	places := snap.Places()
	statuses := snap.Statuses()
	rows := make([]popup.Row, 0, len(places))
	for _, pl := range places {
		var lp *rex.Pane
		dir := ""
		if pane, ok := snap.Landing(pl); ok {
			p := pane
			lp = &p
			dir = p.Folder
		}
		r := popup.Row{
			ID:     "place:" + pl.Session + ":" + pl.Tab,
			Title:  pl.Label,
			Detail: tilde(home, dir),
			Data:   sessionRowData{place: pl, pane: lp, dir: dir},
		}
		if st, ok := statuses[pl.Label]; ok {
			r.Tag = statusTag(st)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func loadAgentRows(b rex.Backend, home string) ([]popup.Row, error) {
	snap, err := b.Snapshot()
	if err != nil {
		return nil, err
	}
	ps := snap.Agents()
	slices.SortFunc(ps, func(a, b rex.Pane) int {
		return cmp.Or(cmp.Compare(a.Status, b.Status), b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID))
	})
	rows := make([]popup.Row, len(ps))
	for i, p := range ps {
		placeLabel := cmp.Or(p.TabName, p.Label)
		parts := slices.DeleteFunc([]string{placeLabel, tilde(home, p.Folder), p.App}, func(v string) bool { return v == "" })
		rows[i] = popup.Row{
			ID:        "agent:" + p.ID,
			Title:     cmp.Or(p.Title, placeLabel),
			Detail:    strings.Join(parts, " · "),
			Qualifier: relAge(p.Updated),
			Tag:       statusTag(p.Status),
			Data:      p,
		}
	}
	return rows, nil
}

func filesDrillAction(b rex.Backend, opts Options, dirOf func(popup.Row) string) popup.Action {
	return popup.Action{
		Key:  "ctrl+f",
		Help: "files",
		When: func(_ int, r popup.Row) bool { return dirOf(r) != "" },
		Run: func(r popup.Row) tea.Cmd {
			return popup.Push(Files(b, dirOf(r), opts))
		},
	}
}

func diffAction(b rex.Backend, opts Options, target func(popup.Row) (string, *worktree.Info)) popup.Action {
	return popup.Action{
		Key:  "ctrl+g",
		Help: "diff",
		When: func(_ int, r popup.Row) bool {
			dir, _ := target(r)
			return dir != ""
		},
		Run: func(r popup.Row) tea.Cmd {
			dir, wt := target(r)
			return popup.Do(func() error { return openDiff(b, opts, dir, wt) }, popup.Quit)
		},
	}
}

func openDir(b rex.Backend, opts Options, dir string) error {
	if opts.Open != nil {
		return opts.Open(dir)
	}
	home := opts.home()
	snap, err := b.Snapshot()
	if err != nil {
		return err
	}
	label := worktree.LabelFor(dir, home)
	place, found := snap.Find(label)
	if !found {
		place, err = b.Create(label, dir, []layout.Pane{{}})
		if err != nil {
			return err
		}
	}
	return b.Show(place)
}

func openDiff(b rex.Backend, opts Options, dir string, wt *worktree.Info) error {
	if opts.Diff != nil {
		return opts.Diff(dir, wt)
	}
	cmd := []string{"env", "LESS=RX", "git", "-C", dir, "diff"}
	if wt != nil {
		if base := worktree.DefaultBranch(dir); base != "" {
			cmd = []string{"env", "LESS=RX", "git", "-C", dir, "diff", base + "...HEAD"}
		}
	}
	return runInTab(b, opts.home(), dir, cmd)
}

func removeWorktreeCmd(b rex.Backend, opts Options, wt worktree.Info) tea.Cmd {
	name := wt.Project + "/" + wt.Name
	return func() tea.Msg {
		var err error
		if opts.RemoveWorktree != nil {
			err = opts.RemoveWorktree(wt)
		} else {
			err = defaultRemoveWorktree(b, opts.home(), wt)
		}
		if err != nil {
			return popup.Reload(err.Error())
		}
		return popup.Reload("removed " + name)
	}
}

func defaultRemoveWorktree(b rex.Backend, home string, wt worktree.Info) error {
	mainRepo, err := worktree.MainCheckout(wt.Path)
	if err != nil {
		return err
	}
	branch, _ := worktree.Git(wt.Path, "branch", "--show-current")
	if _, err := worktree.Git(mainRepo, "worktree", "remove", wt.Path); err != nil {
		return err
	}
	var branchErr error
	if branch != "" {
		branchErr = worktree.DeleteBranch(mainRepo, branch, false)
	}
	if place, found, err := rex.Find(b, worktree.LabelFor(wt.Path, home)); err == nil && found {
		if err := b.Kill(place); err != nil {
			return err
		}
	}
	return branchErr
}

func runInTab(b rex.Backend, home, dir string, command []string) error {
	snap, err := b.Snapshot()
	if err != nil {
		return err
	}
	place, found := snap.Find(worktree.LabelFor(dir, home))
	if !found {
		place, err = b.Create(worktree.LabelFor(dir, home), dir, []layout.Pane{{Run: layout.Line(command), Focus: true}})
		if err != nil {
			return err
		}
		return b.Show(place)
	}
	tab, err := b.Tab(place, dir, command...)
	if err != nil {
		return err
	}
	return b.Show(tab)
}

func capturePane(b rex.Backend, pane rex.Pane) (popup.Screen, bool) {
	text, err := b.Capture(pane)
	if err != nil || strings.TrimSpace(text) == "" {
		return "", false
	}
	return popup.Tail(text), true
}

func captureWorktreePane(b rex.Backend, home, dir string) (popup.Screen, bool) {
	snap, err := b.Snapshot()
	if err != nil {
		return "", false
	}
	pl, ok := snap.Find(worktree.LabelFor(dir, home))
	if !ok {
		return "", false
	}
	pane, ok := snap.Landing(pl)
	if !ok {
		return "", false
	}
	return capturePane(b, pane)
}

func folderPreview(dir string) string {
	if dir == "" {
		return ""
	}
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
	lines := []string{popup.Bold.Render("branch: ") + popup.Accent.Render(branch)}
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
