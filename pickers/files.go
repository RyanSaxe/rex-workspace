// 3-tab Files popup (Files, Hidden, Ignored) with git status tags, file ages,
// and pure-Go Chroma syntax highlighting (or optional shell preview command).
package pickers

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Files returns a 3-tab popup browsing files, hidden files, and gitignored
// files under dir with git change tags (new/added/modified), modification ages,
// syntax-highlighted previews, and Enter to edit.
func Files(b rex.Backend, dir string, opts Options) popup.Popup {
	return popup.Popup{
		Noun:    "files",
		OneLine: true,
		Tabs: []popup.Tab{
			{Name: "Files", Empty: "No files."},
			{Name: "Hidden", Empty: "No hidden files."},
			{Name: "Ignored", Empty: "No ignored files."},
		},
		Load: func(tab int, _ func([]popup.Row)) ([]popup.Row, error) {
			files, err := worktree.ListFiles(dir, worktree.FileMode(tab))
			if err != nil {
				return nil, err
			}
			changed := gitChanges(dir)
			rows := make([]popup.Row, len(files))
			for i, rel := range files {
				abs := filepath.Join(dir, filepath.FromSlash(rel))
				r := popup.Row{ID: rel, Title: rel, Tag: changed[rel], Data: abs}
				if info, statErr := os.Stat(abs); statErr == nil {
					r.Qualifier = relAge(info.ModTime())
				}
				rows[i] = r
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

func gitChanges(dir string) map[string]lipgloss.Style {
	out, _ := worktree.Git(dir, "status", "--porcelain", "--untracked-files=all")
	tags := map[string]lipgloss.Style{}
	for line := range strings.SplitSeq(out, "\n") {
		if len(line) < 4 {
			continue
		}
		code, file := line[:2], line[3:]
		if _, renamed, ok := strings.Cut(file, " -> "); ok {
			file = renamed
		}
		switch {
		case code == "??":
			tags[file] = popup.Green.SetString("new")
		case strings.Contains(code, "A"):
			tags[file] = popup.Green.SetString("added")
		case strings.Contains(code, "M"), strings.Contains(code, "R"):
			tags[file] = popup.Yellow.SetString("modified")
		}
	}
	return tags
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
