// Package agents handles coding-agent CLI specs, settings, prompt formatting
// and workspace trust across built-in and user-configured agent CLIs.
package agents

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Spec defines how rex-workspace launches and passes an initial prompt to a
// coding-agent CLI.
type Spec struct {
	Command         string   `toml:"command"`       // binary name or path; defaults to the agent's map key
	Args            []string `toml:"args"`          // default CLI flags prepended before user flags
	PromptFlag      string   `toml:"prompt_flag"`   // e.g. "--", "-i", "-p", or "" for bare positional
	SettingsKind    string   `toml:"settings_kind"` // "claude", "codex", "agy", or ""
	ClearPromptFlag bool     `toml:"-"`             // when true in an override, clears a built-in agent's PromptFlag
}

// Known lists the coding-agent CLIs with built-in presets.
var Known = []string{"claude", "codex", "agy", "pi", "copilot"}

// BuiltinSpecs returns the default launch specifications for popular coding
// agent CLIs. Callers may override or extend these from config.toml.
func BuiltinSpecs() map[string]Spec {
	return map[string]Spec{
		"claude":  {Command: "claude", PromptFlag: "--", SettingsKind: "claude"},
		"codex":   {Command: "codex", PromptFlag: "--", SettingsKind: "codex"},
		"agy":     {Command: "agy", PromptFlag: "-i", SettingsKind: "agy"},
		"pi":      {Command: "pi", PromptFlag: ""},
		"copilot": {Command: "copilot", PromptFlag: "-i"},
	}
}

// ResolveSpec looks up name in overrides merged over BuiltinSpecs.
func ResolveSpec(name string, overrides map[string]Spec) (Spec, bool) {
	specs := BuiltinSpecs()
	for k, v := range overrides {
		base := specs[k]
		if v.Command != "" {
			base.Command = v.Command
		} else if base.Command == "" {
			base.Command = k
		}
		if len(v.Args) > 0 {
			base.Args = v.Args
		}
		if v.PromptFlag != "" || v.ClearPromptFlag {
			base.PromptFlag = v.PromptFlag
		}
		if v.SettingsKind != "" {
			base.SettingsKind = v.SettingsKind
		}
		specs[k] = base
	}
	spec, ok := specs[name]
	if ok && spec.Command == "" {
		spec.Command = name
	}
	return spec, ok
}

// AvailableNames returns sorted agent names from BuiltinSpecs plus overrides.
func AvailableNames(overrides map[string]Spec) []string {
	specs := BuiltinSpecs()
	maps.Copy(specs, overrides)
	return slices.Sorted(maps.Keys(specs))
}

// IsKnown reports whether name is one of the built-in agent presets.
func IsKnown(name string) bool {
	return slices.Contains(Known, name)
}

// Names lists Known as prose, such as "claude, codex, agy, pi and copilot".
func Names() string {
	return strings.Join(Known[:len(Known)-1], ", ") + " and " + Known[len(Known)-1]
}

// CommandForSpec returns the command words for launching spec with extra flags.
func CommandForSpec(spec Spec, flags []string) []string {
	out := make([]string, 0, 1+len(spec.Args)+len(flags))
	out = append(out, spec.Command)
	out = append(out, spec.Args...)
	return append(out, flags...)
}

// PromptArgsForSpec returns the CLI words that pass prompt to spec, or nil when
// prompt is empty.
func PromptArgsForSpec(spec Spec, prompt string) []string {
	if prompt == "" {
		return nil
	}
	if spec.PromptFlag == "" {
		return []string{prompt}
	}
	return []string{spec.PromptFlag, prompt}
}

// PromptArgs returns the CLI words that pass prompt to a built-in agent, or
// nil when prompt is empty.
func PromptArgs(agent, prompt string) []string {
	spec, ok := ResolveSpec(agent, nil)
	if !ok {
		if prompt == "" {
			return nil
		}
		return []string{"--", prompt}
	}
	return PromptArgsForSpec(spec, prompt)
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
