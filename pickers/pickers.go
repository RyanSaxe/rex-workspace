// Package pickers exports rws's built-in Rex popups (Go, Folders, Worktrees,
// Sessions, Agents, Files, Keys) and NewWorktreeRequest/Options so custom Go
// wrappers can reuse and extend them with popup.Combine.
package pickers

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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

// NewWorktreeRequest carries the answers collected by Worktrees' Ctrl-T prompt.
type NewWorktreeRequest struct {
	From   string
	Name   string
	Agent  string
	Flags  []string
	Prompt string
}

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
	DefaultAgent   string
	ListWorktrees  func(snapshot func() (rex.Snapshot, error)) ([]worktree.Info, error)
	Open           func(dir string) error
	OpenFile       func(dir, path string) error
	CreateWorktree func(req NewWorktreeRequest) error
	RemoveWorktree func(wt worktree.Info, force bool) error

	sharedWalk     func(tab int, show func([]folderEntry)) ([]folderEntry, error)
	sharedSnapshot func(tab int, show func(rex.Snapshot)) (rex.Snapshot, error)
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

func (o Options) syntaxTheme() string { return cmp.Or(o.SyntaxTheme, "terminal16") }

func (o Options) editor() string {
	return cmp.Or(o.Editor, os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi")
}

type folderEntry struct {
	dir      string
	at       time.Time
	bookmark bool
}

type placeRow struct {
	dir  string
	at   rex.Place
	pane rex.Pane
}

// perLoad shares one walk or snapshot across tabs of a single load cycle.
func perLoad[T any](work func(report func(T)) (T, error)) func(tab int, progress func(T)) (T, error) {
	var (
		mu    sync.Mutex
		run   func(progress func(T)) (T, error)
		asked map[int]bool
	)
	return func(tab int, progress func(T)) (T, error) {
		mu.Lock()
		if run == nil || asked[tab] {
			run, asked = onceWork(work), map[int]bool{}
		}
		asked[tab] = true
		this := run
		mu.Unlock()
		return this(progress)
	}
}

func onceWork[T any](work func(report func(T)) (T, error)) func(progress func(T)) (T, error) {
	var (
		do     sync.Once
		result T
		err    error
	)
	return func(progress func(T)) (T, error) {
		do.Do(func() {
			if progress == nil {
				progress = func(T) {}
			}
			result, err = work(progress)
		})
		return result, err
	}
}

// Go returns the default 4-tab popup (Folders, Worktrees, Sessions, Agents)
// composed via popup.Combine, opening on startTab and sharing one folder walk
// and Rex snapshot per load cycle across all four tabs.
func Go(b rex.Backend, opts Options, startTab int) popup.Popup {
	shared := opts
	shared.sharedWalk = perLoad(func(report func([]folderEntry)) ([]folderEntry, error) {
		return collectFolders(opts, report), nil
	})
	shared.sharedSnapshot = perLoad(func(func(rex.Snapshot)) (rex.Snapshot, error) {
		return b.Snapshot()
	})
	p := popup.Combine(
		Folders(b, shared),
		Worktrees(b, shared),
		Sessions(b, shared),
		Agents(b, shared),
	)
	p.Noun = "folders, worktrees, sessions and agents"
	p.Start = startTab
	return p
}

// Folders returns a single-tab popup listing repositories, worktrees, and
// bookmarks sorted by latest git activity, streaming rows progressively, with
// live pane previews when open and Ctrl-X confirmation close / Ctrl-F files.
func Folders(b rex.Backend, opts Options) popup.Popup {
	return popup.Popup{
		Noun: "folders",
		Tabs: []popup.Tab{{Name: "Folders", Empty: "No repositories, worktrees or bookmarks."}},
		Load: func(_ int, show func([]popup.Row)) ([]popup.Row, error) {
			return loadFolderTab(b, opts, show)
		},
		Fetch: func(r popup.Row) (any, error) {
			return fetchPlacePreview(b, r)
		},
		Actions: placeActions(b, opts),
	}
}

func loadFolderTab(b rex.Backend, opts Options, show func([]popup.Row)) ([]popup.Row, error) {
	var progress func([]folderEntry)
	if show != nil {
		progress = func(fs []folderEntry) {
			show(buildFolderRows(opts, fs, rex.Snapshot{}))
		}
	}
	var fs []folderEntry
	if opts.sharedWalk != nil {
		fs, _ = opts.sharedWalk(TabFolders, progress)
	} else {
		fs = collectFolders(opts, progress)
	}
	snap, err := loadSnapshot(b, opts, TabFolders)
	return buildFolderRows(opts, fs, snap), err
}

// Sessions returns a single-tab popup listing open Rex sessions and named tabs
// with running program/agent status tags, live pane previews, Ctrl-X
// confirmation close, and Ctrl-F files.
func Sessions(b rex.Backend, opts Options) popup.Popup {
	return popup.Popup{
		Noun: "sessions",
		Tabs: []popup.Tab{{Name: "Sessions", Empty: "No sessions are running."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			snap, err := loadSnapshot(b, opts, TabSessions)
			if err != nil {
				return nil, err
			}
			var fs []folderEntry
			if opts.sharedWalk != nil {
				fs, _ = opts.sharedWalk(TabSessions, nil)
			} else {
				fs = collectFolders(opts, nil)
			}
			return buildSessionRows(opts, fs, snap), nil
		},
		Fetch: func(r popup.Row) (any, error) {
			return fetchPlacePreview(b, r)
		},
		Actions: placeActions(b, opts),
	}
}

// Agents returns a single-tab popup listing running agents across Rex sorted
// by latest report (most recent first), with live terminal tail previews,
// Enter to focus, and Ctrl-S inline send when the backend implements rex.Sender.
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
		Tabs: []popup.Tab{{Name: "Agents", Empty: "No terminal reports a program status."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			snap, err := loadSnapshot(b, opts, TabAgents)
			if err != nil {
				return nil, err
			}
			return buildAgentRows(opts.home(), snap), nil
		},
		Fetch: func(r popup.Row) (any, error) {
			pane, ok := r.Data.(rex.Pane)
			if !ok {
				return "", nil
			}
			if screen, captured := capturePane(b, pane); captured {
				return screen, nil
			}
			return folderSummary(pane.Folder), nil
		},
		Actions: actions,
	}
}

func loadSnapshot(b rex.Backend, opts Options, tab int) (rex.Snapshot, error) {
	if opts.sharedSnapshot != nil {
		return opts.sharedSnapshot(tab, nil)
	}
	return b.Snapshot()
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

func placeActions(b rex.Backend, opts Options) []popup.Action {
	return []popup.Action{
		{Key: "enter", Help: "go", Run: func(r popup.Row) tea.Cmd {
			p := r.Data.(placeRow)
			return popup.Do(func() error {
				if p.at.Session != "" {
					return b.Show(p.at)
				}
				return openDir(b, opts, p.dir)
			}, popup.Quit)
		}},
		{
			Key: "ctrl+x", Help: "close",
			When: func(_ int, r popup.Row) bool {
				p, ok := r.Data.(placeRow)
				return ok && p.at.Session != ""
			},
			Run: func(r popup.Row) tea.Cmd {
				at := r.Data.(placeRow).at
				return popup.Ask("Close "+r.Title+" and everything running in it? (y/N)", func(answer string) tea.Cmd {
					if !strings.EqualFold(answer, "y") {
						return nil
					}
					return popup.Do(func() error { return b.Kill(at) }, popup.Reload("closed "+r.Title))
				})
			},
		},
		filesDrillAction(b, opts, func(r popup.Row) string {
			p, _ := r.Data.(placeRow)
			return p.dir
		}),
	}
}

func fetchPlacePreview(b rex.Backend, r popup.Row) (any, error) {
	d, ok := r.Data.(placeRow)
	if !ok {
		return nil, nil
	}
	if d.pane.ID != "" {
		out, err := b.Capture(d.pane)
		return popup.Tail(out), err
	}
	if d.dir != "" {
		return folderSummary(d.dir), nil
	}
	return nil, nil
}

// collectFolders lists worktrees, bookmarks, and discovered repositories sorted
// by latest git activity, calling found progressively as batches arrive.
func collectFolders(opts Options, found func([]folderEntry)) []folderEntry {
	var fs []folderEntry
	listed := map[string]bool{}
	marks := opts.Bookmarks
	add := func(dirs []string) {
		changed := false
		for _, d := range dirs {
			if d == "" || listed[d] {
				continue
			}
			if info, err := os.Stat(d); err == nil && info.IsDir() {
				listed[d] = true
				fs = append(fs, folderEntry{dir: d, at: worktree.Activity(d), bookmark: slices.Contains(marks, d)})
				changed = true
			}
		}
		if !changed {
			return
		}
		slices.SortStableFunc(fs, func(a, b folderEntry) int { return b.at.Compare(a.at) })
		if found != nil {
			found(slices.Clone(fs))
		}
	}
	wts, _ := filepath.Glob(filepath.Join(opts.worktreeRoot(), "*", "*", ".git"))
	wtDirs := make([]string, len(wts))
	for i, w := range wts {
		wtDirs[i] = filepath.Dir(w)
	}
	add(slices.Concat(wtDirs, marks))
	walkRepoBatches(opts, add)
	return fs
}

func walkRepoBatches(opts Options, add func([]string)) {
	roots := opts.ScanRoots
	if len(roots) == 0 {
		roots = []string{opts.home()}
	}
	wtBase := filepath.Base(opts.worktreeRoot())
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
			add([]string{root})
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == wtBase {
				continue
			}
			if repos := worktree.DiscoverRepos([]string{filepath.Join(root, e.Name())}); len(repos) > 0 {
				add(repos)
			}
		}
	}
}

func buildFolderRows(opts Options, fs []folderEntry, snap rex.Snapshot) []popup.Row {
	home, wtRoot := opts.home(), opts.worktreeRoot()
	places := firstPlacesByLabel(snap)
	rows := make([]popup.Row, 0, len(fs))
	for _, f := range fs {
		at, open := places[worktree.LabelFor(f.dir, home)]
		pane, _ := snap.Landing(at)
		r := popup.Row{
			ID:        "folder:" + f.dir,
			Title:     folderTitle(wtRoot, f.dir),
			Detail:    tilde(home, f.dir),
			Qualifier: relAge(f.at),
			Data:      placeRow{dir: f.dir, at: at, pane: pane},
		}
		switch {
		case open && at.Named:
			r.Tag = popup.Green.SetString("tab")
		case open:
			r.Tag = popup.Green.SetString("session")
		case f.bookmark:
			r.Tag = popup.Dim.SetString("bookmark")
		}
		rows = append(rows, r)
	}
	return rows
}

func firstPlacesByLabel(snap rex.Snapshot) map[string]rex.Place {
	places := map[string]rex.Place{}
	for _, p := range snap.Places() {
		if _, ok := places[p.Label]; !ok {
			places[p.Label] = p
		}
	}
	return places
}

func buildSessionRows(opts Options, fs []folderEntry, snap rex.Snapshot) []popup.Row {
	home := opts.home()
	dirs := map[string]string{}
	for _, f := range fs {
		dirs[worktree.LabelFor(f.dir, home)] = f.dir
	}
	places := snap.Places()
	rows := make([]popup.Row, len(places))
	for i, at := range places {
		dir, tag := dirs[at.Label], popup.Dim.SetString("open")
		pane, ok := snap.Landing(at)
		if ok {
			tag = doingTag(pane)
		}
		if dir == "" {
			dir = pane.Folder
		}
		rows[i] = popup.Row{
			ID:     "place:" + at.Session + ":" + at.Tab,
			Title:  at.Label,
			Detail: tilde(home, dir),
			Tag:    tag,
			Data:   placeRow{dir: dir, at: at, pane: pane},
		}
	}
	return rows
}

func buildAgentRows(home string, snap rex.Snapshot) []popup.Row {
	ps := snap.Agents()
	// Sort purely by recency (latest report first), matching original ws.
	slices.SortFunc(ps, func(a, b rex.Pane) int {
		return cmp.Or(b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID))
	})
	rows := make([]popup.Row, len(ps))
	for i, p := range ps {
		app := p.App
		if app == "claude-code" {
			app = ""
		}
		placeLabel := cmp.Or(p.TabName, p.Label)
		parts := slices.DeleteFunc([]string{placeLabel, tilde(home, p.Folder), app}, func(v string) bool { return v == "" })
		rows[i] = popup.Row{
			ID:        "agent:" + p.ID,
			Title:     cmp.Or(p.Title, placeLabel),
			Detail:    strings.Join(parts, " · "),
			Qualifier: relAge(p.Updated),
			Tag:       statusTag(p.Status),
			Data:      p,
		}
	}
	return rows
}

func folderTitle(wtRoot, dir string) string {
	if rel, err := filepath.Rel(wtRoot, dir); err == nil && !strings.HasPrefix(rel, "..") && strings.Count(rel, "/") == 1 {
		return rel
	}
	return filepath.Base(dir)
}

func doingTag(p rex.Pane) lipgloss.Style {
	if p.Status != rex.Open {
		return statusTag(p.Status)
	}
	return popup.Dim.SetString(cmp.Or(p.Program, "open"))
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

func gitSummary(dir string) string {
	if dir == "" {
		return ""
	}
	status, err := worktree.Git(dir, "-c", "color.ui=always", "status", "--short", "--branch")
	if err != nil {
		return popup.Dim.Render("not a git repository")
	}
	logOut, _ := worktree.Git(dir, "-c", "color.ui=always", "log", "--oneline", "--decorate", "-100")
	return status + "\n\n" + logOut
}

func folderSummary(dir string) string {
	if dir == "" {
		return ""
	}
	summary := gitSummary(dir)
	tree := worktree.Tree(dir, 2, 25)
	if status, logOut, ok := strings.Cut(summary, "\n\n"); ok && tree != "" {
		return status + "\n\n" + tree + "\n\n" + logOut
	}
	if tree != "" {
		return summary + "\n\n" + tree
	}
	return summary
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
	day, age := 24*time.Hour, time.Since(t)
	units := []time.Duration{365 * day, 30 * day, 7 * day, day, time.Hour, time.Minute}
	for i, name := range []string{"y", "mo", "w", "d", "h", "m"} {
		if age >= units[i] {
			return fmt.Sprintf("%d%s", age/units[i], name)
		}
	}
	return "now"
}
