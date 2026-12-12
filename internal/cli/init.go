// Subcommand `rws init` installs embedded Rex Lua helpers, starter config, and
// optional Agent Skill files.
package cli

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"

	rexworkspace "github.com/RyanSaxe/rex-workspace"
)

const starterConfig = `# rws configuration (see docs/guides/configuration.md)
# agent = "claude"
# layout = "agent"
open_as = "tab"
# worktree_root = "~/worktrees"
# editor = "nvim"
# syntax_theme = "terminal16"
# file_preview = "bat --color=always --style=numbers --line-range=:500 {file}"
# header_image = "auto" # "auto" (local Rexie), "none", or "~/path/to/art.png"
# accent = "#89b4fa"    # overrides the accent detected from header_image
`

func (e Env) runInit(installSkill bool) error {
	rexDir := filepath.Join(cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(e.Home, ".config")), "rex")
	if err := os.MkdirAll(rexDir, 0o750); err != nil { //nolint:gosec // creates user's XDG rex config directory
		return err
	}
	luaPath := filepath.Join(rexDir, "rws.lua")
	if err := os.WriteFile(luaPath, []byte(rexworkspace.LuaPlugin), 0o600); err != nil { //nolint:gosec // installs embedded rws.lua into user's XDG rex config directory
		return err
	}
	fmt.Printf("wrote %s\n", luaPath)

	cfgPath := filepath.Join(e.ConfigDir, "config.toml")
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		if err := os.MkdirAll(e.ConfigDir, 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(cfgPath, []byte(starterConfig), 0o600); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", cfgPath)
	}

	if installSkill {
		skillPath := filepath.Join(e.Home, ".agents", "skills", "rws", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(skillPath), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(skillPath, []byte(rexworkspace.SkillDoc), 0o600); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", skillPath)
	}

	fmt.Printf(`
Add to %s (pick any keybinds you like):

  require("rws").setup({
    keybinds = {
      go = "alt+o",
      worktrees = "alt+w",
      sessions = "alt+s",
      agents = "alt+a",
      keys = "alt+/",
    },
  })
`, filepath.Join(rexDir, "init.lua"))
	return nil
}
