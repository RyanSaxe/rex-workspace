// Package agents handles coding-agent CLI settings, prompt formatting and
// workspace trust for Claude Code, Codex and Antigravity CLI.
package agents

import (
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Known lists the coding-agent CLIs that rex-workspace launches.
var Known = []string{"claude", "codex", "agy"}

// IsKnown reports whether name is one of Known.
func IsKnown(name string) bool {
	return slices.Contains(Known, name)
}

// Names lists Known as prose, such as "claude, codex and agy".
func Names() string {
	return strings.Join(Known[:len(Known)-1], ", ") + " and " + Known[len(Known)-1]
}

// PromptArgs returns the CLI words that pass prompt to agent, or nil when
// prompt is empty. claude and codex take a positional prompt after -- so
// variadic flags such as --add-dir do not swallow it; agy takes -i.
func PromptArgs(agent, prompt string) []string {
	if prompt == "" {
		return nil
	}
	if agent == "agy" {
		return []string{"-i", prompt}
	}
	return []string{"--", prompt}
}

// AntigravitySettingsPath returns the path to Antigravity's settings.json,
// honoring ANTIGRAVITY_APP_DATA_DIR when set.
func AntigravitySettingsPath(home string) string {
	return filepath.Join(cmp.Or(os.Getenv("ANTIGRAVITY_APP_DATA_DIR"), filepath.Join(home, ".gemini", "antigravity-cli")), "settings.json")
}

// SplitAgyModel splits an Antigravity model label such as
// "Gemini 4 Neon (High)" into its model name and effort level when the
// parenthesized suffix is one of agy's effort levels.
func SplitAgyModel(label string) (model, effort string) {
	if i := strings.LastIndex(label, " ("); i > 0 && strings.HasSuffix(label, ")") {
		level := strings.ToLower(label[i+2 : len(label)-1])
		if slices.Contains([]string{"low", "medium", "high", "xhigh", "max"}, level) {
			return label[:i], level
		}
	}
	return label, ""
}

// Settings reads the model and effort configured in agent's own settings file,
// returning "" for any unset value. CLAUDE_CONFIG_DIR, CODEX_HOME and
// ANTIGRAVITY_APP_DATA_DIR override the default directories under home.
func Settings(home, agent string) (model, effort string, err error) {
	switch agent {
	case "claude":
		var s struct {
			Model       string `json:"model"`
			EffortLevel string `json:"effortLevel"`
		}
		var data []byte
		data, err = os.ReadFile(filepath.Join(cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")), "settings.json")) //nolint:gosec // reads user's local Claude settings from CLAUDE_CONFIG_DIR or ~/.claude
		if err == nil {
			err = json.Unmarshal(data, &s)
		}
		model, effort = s.Model, s.EffortLevel
	case "codex":
		var s struct {
			Model  string `toml:"model"`
			Effort string `toml:"model_reasoning_effort"`
		}
		_, err = toml.DecodeFile(filepath.Join(cmp.Or(os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex")), "config.toml"), &s)
		model, effort = s.Model, s.Effort
	case "agy":
		var s struct {
			Model string `json:"model"`
		}
		var data []byte
		data, err = os.ReadFile(AntigravitySettingsPath(home)) //nolint:gosec // reads user's local Antigravity settings from ANTIGRAVITY_APP_DATA_DIR or ~/.gemini
		if err == nil {
			err = json.Unmarshal(data, &s)
		}
		model, effort = SplitAgyModel(s.Model)
	}
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return model, effort, err
}

func tilde(home, p string) string {
	if home != "" && (p == home || strings.HasPrefix(p, home+"/")) {
		return "~" + p[len(home):]
	}
	return p
}
