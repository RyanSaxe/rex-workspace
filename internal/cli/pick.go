// Popup dispatch, JSON palette export, and shared formatting helpers for rws pick.
package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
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
	return popup.Run(p, draw, popup.Placeholder(b))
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
	wtRoot := e.worktreeRoot(cfg)
	fs := e.collectFolders(cfg)
	snap, _ := b.Snapshot()
	places := firstPlaces(snap)
	items := make([]pickItem, 0, len(fs))
	for _, f := range fs {
		at, open := places[worktree.LabelFor(f.dir, e.Home)]
		icon, title := folderIconTitle(wtRoot, f.dir)
		items = append(items, pickItem{
			ID:       f.dir,
			Title:    title,
			Subtitle: tilde(e.Home, f.dir),
			Icon:     icon,
			Detail:   folderPickDetail(at, open, f.bookmark),
		})
	}
	return items, nil
}

func firstPlaces(snap rex.Snapshot) map[string]rex.Place {
	places := map[string]rex.Place{}
	for _, p := range snap.Places() {
		if _, ok := places[p.Label]; !ok {
			places[p.Label] = p
		}
	}
	return places
}

func folderIconTitle(wtRoot, dir string) (icon, title string) {
	if worktree.IsWorktree(wtRoot, dir) {
		if rel, err := filepath.Rel(wtRoot, dir); err == nil {
			return "branch", rel
		}
		return "branch", filepath.Base(dir)
	}
	return "folder", filepath.Base(dir)
}

func folderPickDetail(at rex.Place, open, bookmark bool) string {
	switch {
	case open && at.Named:
		return "tab"
	case open:
		return "session"
	case bookmark:
		return "bookmark"
	default:
		return ""
	}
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
		app := p.App
		if app == "claude-code" {
			app = ""
		}
		placeLabel := cmp.Or(p.TabName, p.Label)
		sub := strings.Join(slices.DeleteFunc([]string{placeLabel, tilde(e.Home, p.Folder), app}, func(v string) bool { return v == "" }), " · ")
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

func tilde(home, p string) string {
	if home != "" && (p == home || strings.HasPrefix(p, home+"/")) {
		return "~" + p[len(home):]
	}
	return p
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
