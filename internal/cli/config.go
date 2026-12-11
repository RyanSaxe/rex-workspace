// Package cli implements the rws command-line interface and generic Rex popups.
package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"github.com/RyanSaxe/rex-workspace/agents"
)

// Config holds the user's defaults from ~/.config/rws/config.toml.
type Config struct {
	Agent        string `toml:"agent"`
	OpenAs       string `toml:"open_as"`
	WorktreeRoot string `toml:"worktree_root"`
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
	c := Config{OpenAs: "tab"}
	path := filepath.Join(e.ConfigDir, "config.toml")
	if _, err := toml.DecodeFile(path, &c); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return c, fmt.Errorf("reading %s: %w", path, err)
		}
		return c, nil
	}
	if c.Agent != "" && !agents.IsKnown(c.Agent) {
		return c, fmt.Errorf("%s names agent %q, supported agents are %s", path, c.Agent, agents.Names())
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
	"review": `
[[pane]]
run = "nvim gh://{pr}"
focus = true
`,
	"file": `
[[pane]]
run = "nvim {file}"
focus = true
`,
}
