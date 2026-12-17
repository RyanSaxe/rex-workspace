// Built-in CLI popup wiring: delegates Go, Files, and Keys popups to the
// exported pickers package with rws's config and workspace lifecycle callbacks.
package cli

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/RyanSaxe/rex-workspace/pickers"
	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
)

const (
	goTabFolders   = pickers.TabFolders
	goTabWorktrees = pickers.TabWorktrees
	goTabSessions  = pickers.TabSessions
	goTabAgents    = pickers.TabAgents
)

func (e Env) pickerOptions(b rex.Backend, cfg Config) pickers.Options {
	return pickers.Options{
		Home:          e.Home,
		WorktreeRoot:  e.worktreeRoot(cfg),
		ScanRoots:     e.scanRoots(cfg),
		Bookmarks:     e.bookmarks(cfg),
		SyntaxTheme:   cfg.SyntaxTheme,
		FilePreview:   cfg.FilePreview,
		Editor:        e.editor(cfg),
		DefaultAgent:  cfg.Agent,
		ListWorktrees: e.listWorktrees,
		Open: func(dir string) error {
			return e.openPlace(b, dir, startOpts{show: true})
		},
		OpenFile: func(dir, path string) error {
			return e.openFile(b, cfg, dir, path)
		},
		CreateWorktree: func(req pickers.NewWorktreeRequest) error {
			return e.newWorktree(b, req.From, req.Name, "", startOpts{
				layout: "agent",
				agent:  req.Agent,
				flags:  req.Flags,
				prompt: req.Prompt,
				show:   true,
			})
		},
		RemoveWorktree: func(wt worktree.Info, force bool) error {
			return e.removeWorktree(b, wt.Project+"/"+wt.Name, force)
		},
	}
}

func (e Env) goPopup(b rex.Backend, cfg Config, startTab int) popup.Popup {
	return pickers.Go(b, e.pickerOptions(b, cfg), startTab)
}

func (e Env) filesPopup(b rex.Backend, cfg Config, dir string) popup.Popup {
	return pickers.Files(b, dir, e.pickerOptions(b, cfg))
}

func (e Env) keysPopup(b rex.Backend) popup.Popup {
	return pickers.Keys(b)
}

type folderItem struct {
	dir      string
	bookmark bool
}

func (e Env) collectFolders(cfg Config) []folderItem {
	marks := e.bookmarks(cfg)
	seen := map[string]bool{}
	var out []folderItem
	add := func(dir string) {
		if dir == "" || seen[dir] {
			return
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			seen[dir] = true
			out = append(out, folderItem{dir: dir, bookmark: slices.Contains(marks, dir)})
		}
	}
	wts, _ := filepath.Glob(filepath.Join(e.worktreeRoot(cfg), "*", "*", ".git"))
	for _, w := range wts {
		add(filepath.Dir(w))
	}
	for _, bm := range marks {
		add(bm)
	}
	worktree.WalkRepos(e.scanRoots(cfg), []string{filepath.Base(e.worktreeRoot(cfg))}, func(batch []string) {
		for _, repo := range batch {
			add(repo)
		}
	})
	slices.SortStableFunc(out, func(a, b folderItem) int {
		return worktree.Activity(b.dir).Compare(worktree.Activity(a.dir))
	})
	return out
}
