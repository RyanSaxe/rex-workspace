// 3-tab Files popup (Files, Hidden, Ignored) with pure-Go Chroma syntax
// highlighting or an optional shell preview command.
package pickers

import (
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	tea "github.com/charmbracelet/bubbletea"
)

// Files returns a 3-tab popup browsing files, hidden files, and gitignored
// files under dir with syntax-highlighted previews and Enter to edit.
func Files(b rex.Backend, dir string, opts Options) popup.Popup {
	return popup.Popup{
		Noun:    "files",
		OneLine: true,
		Tabs: []popup.Tab{
			{Name: "Files", Empty: "No files found."},
			{Name: "Hidden", Empty: "No hidden files."},
			{Name: "Ignored", Empty: "No ignored files."},
		},
		Load: func(tab int, _ func([]popup.Row)) ([]popup.Row, error) {
			files, err := worktree.ListFiles(dir, worktree.FileMode(tab))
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
			return previewFile(path, opts)
		},
		Actions: []popup.Action{
			{Key: "enter", Help: "edit", Run: func(r popup.Row) tea.Cmd {
				path := r.Data.(string)
				return popup.Do(func() error { return openFile(b, opts, dir, path) }, popup.Quit)
			}},
		},
	}
}

func openFile(b rex.Backend, opts Options, dir, path string) error {
	if opts.OpenFile != nil {
		return opts.OpenFile(dir, path)
	}
	return runInTab(b, opts.home(), dir, []string{opts.editor(), path})
}

func previewFile(path string, opts Options) (string, error) {
	if strings.TrimSpace(opts.FilePreview) != "" {
		return runCustomFilePreview(opts.FilePreview, path)
	}
	return worktree.HighlightFile(path, 500, opts.syntaxTheme())
}

func runCustomFilePreview(template, path string) (string, error) {
	script := strings.ReplaceAll(template, "{file}", `"$1"`)
	if script == template {
		script += ` "$1"`
	}
	out, err := exec.Command("/bin/sh", "-c", script, "sh", path).CombinedOutput() //nolint:gosec // executes user-configured file_preview template
	if err != nil {
		return string(out), err
	}
	return string(out), nil
}
