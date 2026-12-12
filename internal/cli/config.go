// Package cli implements the rws command-line interface, multi-host remote
// orchestration, and the default Go, Files, and Keys Rex popups.
package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/RyanSaxe/rex-workspace/agents"
	"github.com/RyanSaxe/rex-workspace/layout"
)

// Config holds user defaults loaded from ~/.config/rws/config.toml.
type Config struct {
	Agent        string                 `toml:"agent"`
	Layout       string                 `toml:"layout"`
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
	CacheDir    string
	LayoutsDir  string
	Worktrees   string
	Interactive bool
}

func defaultEnv() Env {
	home, _ := os.UserHomeDir()
	cfgDir := cmp.Or(os.Getenv("RWS_CONFIG_DIR"), filepath.Join(cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config")), "rws"))
	cacheDir := filepath.Join(cmp.Or(os.Getenv("XDG_CACHE_HOME"), filepath.Join(home, ".cache")), "rws")
	return Env{
		Home:       home,
		ConfigDir:  cfgDir,
		CacheDir:   cacheDir,
		LayoutsDir: filepath.Join(cfgDir, "layouts"),
		Worktrees:  filepath.Join(home, "worktrees"),
	}
}

func (e Env) loadConfig() (Config, error) {
	c := Config{OpenAs: "tab", SyntaxTheme: "terminal16", HeaderImage: "auto"}
	path := filepath.Join(e.ConfigDir, "config.toml")
	md, err := toml.DecodeFile(path, &c)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return c, fmt.Errorf("reading %s: %w", path, err)
		}
		return c, nil
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return c, fmt.Errorf("%s has unknown key(s): %s", path, strings.Join(keys, ", "))
	}
	for k, spec := range c.Agents {
		spec.Command = expandHome(e.Home, spec.Command)
		if spec.PromptFlag == "" && md.IsDefined("agents", k, "prompt_flag") {
			spec.ClearPromptFlag = true
		}
		c.Agents[k] = spec
	}
	if err := e.validateConfig(path, c); err != nil {
		return c, err
	}
	return c, nil
}

func (e Env) validateConfig(path string, c Config) error {
	if c.Agent != "" {
		if _, ok := agents.ResolveSpec(c.Agent, c.Agents); !ok {
			return fmt.Errorf("%s names unknown agent %q (available: %s)", path, c.Agent, strings.Join(agents.AvailableNames(c.Agents), ", "))
		}
	}
	if c.OpenAs != "tab" && c.OpenAs != "session" {
		return fmt.Errorf("%s sets open_as=%q, want tab or session", path, c.OpenAs)
	}
	if c.Layout != "" {
		if _, err := layout.Load(e.LayoutsDir, c.Layout, builtinLayouts, knownLayoutVars); err != nil {
			return fmt.Errorf("%s sets invalid layout %q: %w", path, c.Layout, err)
		}
	}
	return nil
}

var knownLayoutVars = map[string][]string{
	"{agent}":  nil,
	"{prompt}": nil,
	"{editor}": nil,
	"{pr}":     nil,
	"{file}":   nil,
	"{dir}":    nil,
	"{name}":   nil,
}

func (e Env) worktreeRoot(c Config) string {
	if c.WorktreeRoot != "" {
		return expandHome(e.Home, c.WorktreeRoot)
	}
	return e.Worktrees
}

func (e Env) editor(c Config) string {
	return expandHome(e.Home, cmp.Or(c.Editor, os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi"))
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
