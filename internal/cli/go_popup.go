// Built-in CLI popup wiring: delegates Go, Files, and Keys popups to the
// exported pickers package with rws's config and workspace lifecycle callbacks.
package cli

import (
	"os"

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
		ListWorktrees: e.listWorktrees,
		Open: func(dir string) error {
			return e.openPlace(b, dir, startOpts{show: true})
		},
		OpenFile: func(dir, path string) error {
			return e.openFile(b, cfg, dir, path)
		},
		Diff: func(dir string, wt *worktree.Info) error {
			cmd := []string{"env", "LESS=RX", "git", "-C", dir, "diff"}
			if wt != nil {
				if base := worktree.DefaultBranch(dir); base != "" {
					cmd = []string{"env", "LESS=RX", "git", "-C", dir, "diff", base + "...HEAD"}
				}
			}
			return e.runInTab(b, dir, cmd)
		},
		RemoveWorktree: func(wt worktree.Info) error {
			return e.removeWorktree(b, wt.Project+"/"+wt.Name, false)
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
	for _, bm := range e.bookmarks(cfg) {
		add(bm)
	}
	for _, repo := range worktree.DiscoverRepos(e.scanRoots(cfg)) {
		add(repo)
	}
	return out
}
