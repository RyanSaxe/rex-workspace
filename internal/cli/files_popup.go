// 3-tab Files drill-down popup (Files, Hidden, Ignored) using pure-Go/git file
// listing and Chroma syntax highlighting (or optional config.file_preview).
package cli

import (
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	tea "github.com/charmbracelet/bubbletea"
)

func (e Env) filesPopup(b rex.Backend, cfg Config, dir string) popup.Popup {
	return popup.Popup{
		Noun:    "files",
		OneLine: true,
		Tabs: []popup.Tab{
			{Name: "Files", Empty: "No files found."},
			{Name: "Hidden", Empty: "No hidden files."},
			{Name: "Ignored", Empty: "No ignored files."},
		},
		Load: func(tab int, _ func([]popup.Row)) ([]popup.Row, error) {
			mode := worktree.FileMode(tab)
			files, err := worktree.ListFiles(dir, mode)
			if err != nil {
				return nil, err
			}
			rows := make([]popup.Row, len(files))
			for i, rel := range files {
				rows[i] = popup.Row{
					ID:    rel,
					Title: rel,
					Data:  filepath.Join(dir, filepath.FromSlash(rel)),
				}
			}
			return rows, nil
		},
		Fetch: func(r popup.Row) (any, error) {
			path, ok := r.Data.(string)
			if !ok || path == "" {
				return "", nil
			}
			return previewFile(path, cfg)
		},
		Actions: []popup.Action{
			{Key: "enter", Help: "edit", Run: func(r popup.Row) tea.Cmd {
				path := r.Data.(string)
				ed := e.editor(cfg)
				return popup.Do(func() error { return e.runInTab(b, dir, []string{ed, path}) }, popup.Quit)
			}},
		},
	}
}

func previewFile(path string, cfg Config) (string, error) {
	if strings.TrimSpace(cfg.FilePreview) != "" {
		return runCustomFilePreview(cfg.FilePreview, path)
	}
	return worktree.HighlightFile(path, 500, cfg.SyntaxTheme)
}

func runCustomFilePreview(template, path string) (string, error) {
	script := strings.ReplaceAll(template, "{file}", `"$1"`)
	if script == template {
		script += ` "$1"`
	}
	out, err := exec.Command("/bin/sh", "-c", script, "sh", path).CombinedOutput() //nolint:gosec // executes user-configured file_preview template from config.toml
	if err != nil {
		return string(out), err
	}
	return string(out), nil
}
