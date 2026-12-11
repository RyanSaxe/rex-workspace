// Package cli implements the rws command-line interface, multi-host remote
// orchestration, and the default Go, Files, and Keys Rex popups.
package cli

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	_ "image/png" // decode PNG header images configured in config.toml
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/RyanSaxe/rex-workspace/agents"
	"github.com/RyanSaxe/rex-workspace/kitty"
	"github.com/RyanSaxe/rex-workspace/popup"
)

// Config holds user defaults loaded from ~/.config/rws/config.toml.
type Config struct {
	Agent        string                 `toml:"agent"`
	OpenAs       string                 `toml:"open_as"`
	WorktreeRoot string                 `toml:"worktree_root"`
	Editor       string                 `toml:"editor"`
	HeaderImage  string                 `toml:"header_image"`
	Accent       string                 `toml:"accent"`
	SyntaxTheme  string                 `toml:"syntax_theme"`
	FilePreview  string                 `toml:"file_preview"`
	ScanRoots    []string               `toml:"scan_roots"`
	Bookmarks    []string               `toml:"bookmarks"`
	Agents       map[string]agents.Spec `toml:"agents"`
}

// Env holds resolved paths and interactivity for an rws invocation.
type Env struct {
	Home        string
	ConfigDir   string
	LayoutsDir  string
	Worktrees   string
	Interactive bool
}

func defaultEnv() Env {
	home, _ := os.UserHomeDir()
	cfgDir := cmp.Or(os.Getenv("RWS_CONFIG_DIR"), filepath.Join(cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config")), "rws"))
	return Env{
		Home:       home,
		ConfigDir:  cfgDir,
		LayoutsDir: filepath.Join(cfgDir, "layouts"),
		Worktrees:  filepath.Join(home, "worktrees"),
	}
}

func (e Env) loadConfig() (Config, error) {
	c := Config{OpenAs: "tab", SyntaxTheme: "terminal16"}
	path := filepath.Join(e.ConfigDir, "config.toml")
	if _, err := toml.DecodeFile(path, &c); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return c, fmt.Errorf("reading %s: %w", path, err)
		}
		return c, nil
	}
	if c.Agent != "" {
		if _, ok := agents.ResolveSpec(c.Agent, c.Agents); !ok {
			return c, fmt.Errorf("%s names unknown agent %q (available: %s)", path, c.Agent, strings.Join(agents.AvailableNames(c.Agents), ", "))
		}
	}
	if c.OpenAs != "tab" && c.OpenAs != "session" {
		return c, fmt.Errorf("%s sets open_as=%q, want tab or session", path, c.OpenAs)
	}
	return c, nil
}

func (e Env) worktreeRoot(c Config) string {
	if c.WorktreeRoot != "" {
		return expandHome(e.Home, c.WorktreeRoot)
	}
	return e.Worktrees
}

func (e Env) editor(c Config) string {
	return cmp.Or(c.Editor, os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi")
}

func (e Env) scanRoots(c Config) []string {
	if len(c.ScanRoots) > 0 {
		out := make([]string, len(c.ScanRoots))
		for i, r := range c.ScanRoots {
			out[i] = expandHome(e.Home, r)
		}
		return out
	}
	return []string{e.Home}
}

func (e Env) bookmarks(c Config) []string {
	var list []string
	for _, b := range c.Bookmarks {
		if p := expandHome(e.Home, strings.TrimSpace(b)); p != "" {
			list = append(list, p)
		}
	}
	data, err := os.ReadFile(filepath.Join(e.ConfigDir, "bookmarks"))
	if err == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				list = append(list, expandHome(e.Home, line))
			}
		}
	}
	return list
}

func (e Env) headerArt(c Config, term kitty.Terminal) popup.Art {
	art := popup.Art{Accent: c.Accent}
	if c.HeaderImage == "" || !term.Draws {
		return art
	}
	imgPath := expandHome(e.Home, c.HeaderImage)
	raw, err := os.ReadFile(imgPath) //nolint:gosec // reads user-configured header PNG from config.toml
	if err != nil {
		return art
	}
	cfg, _, err := image.DecodeConfig(strings.NewReader(string(raw)))
	if err != nil || cfg.Height == 0 {
		return art
	}
	rows := 2
	cols := max(2, (cfg.Width*rows*2+cfg.Height-1)/cfg.Height)
	id := kitty.ID(0x525753)
	art.Setup = term.Image(raw, id, cols, rows)
	art.Cells = kitty.Placeholders(id, cols, rows)
	art.Cols = cols
	art.Rows = rows
	return art
}

func expandHome(home, p string) string {
	if p == "~" {
		return home
	}
	if len(p) > 1 && p[:2] == "~/" {
		return filepath.Join(home, p[2:])
	}
	return p
}

var builtinLayouts = map[string]string{
	"agent": `
[[pane]]
run = "{agent} {prompt}"
focus = true

[[pane]]
split = "right"
size = 35
`,
	"file": `
[[pane]]
run = "{editor} {file}"
focus = true
`,
}
