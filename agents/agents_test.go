package agents_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RyanSaxe/rex-workspace/agents"
)

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsAndPromptArgs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(home, ".gemini", "antigravity-cli"))

	writeFile(t, home, ".claude/settings.json", `{"model": "opus[1m]", "effortLevel": "medium"}`)
	writeFile(t, home, ".codex/config.toml", "model = \"gpt-6.1-sol\"\nmodel_reasoning_effort = \"high\"\n")
	writeFile(t, home, ".gemini/antigravity-cli/settings.json", `{"model": "Gemini 4 Neon (High)"}`)

	for agent, want := range map[string]string{
		"claude": "opus[1m] medium",
		"codex":  "gpt-6.1-sol high",
		"agy":    "Gemini 4 Neon high",
	} {
		model, effort, err := agents.Settings(home, agent)
		if got := model + " " + effort; err != nil || got != want {
			t.Errorf("Settings(%s) = %q (%v), want %q", agent, got, err, want)
		}
	}

	if got := agents.PromptArgs("claude", "fix it"); !slices.Equal(got, []string{"--", "fix it"}) {
		t.Errorf("PromptArgs(claude) = %v", got)
	}
	if got := agents.PromptArgs("agy", "fix it"); !slices.Equal(got, []string{"-i", "fix it"}) {
		t.Errorf("PromptArgs(agy) = %v", got)
	}
	if got := agents.PromptArgs("codex", ""); got != nil {
		t.Errorf("PromptArgs(empty) = %v, want nil", got)
	}
}

func TestTrustFolderPreservesConfigsAndWaitsForLock(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	writeFile(t, home, ".claude.json", `{"numStartups": 9007199254740993, "projects": {}}`)
	writeFile(t, home, ".codex/config.toml", "model = \"gpt\"\n")
	writeFile(t, home, ".gemini/antigravity-cli/settings.json", `{"big": 9007199254740993, "trustedWorkspaces": []}`)

	dir := t.TempDir()
	lock := filepath.Join(home, ".claude.json.lock")
	if err := os.Mkdir(lock, 0o750); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- agents.TrustFolder(home, dir) }()
	select {
	case err := <-done:
		t.Fatalf("TrustFolder finished while lock was held: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ rel, want string }{
		{".claude.json", `"numStartups": 9007199254740993`},
		{".claude.json", `"hasTrustDialogAccepted": true`},
		{".codex/config.toml", `trust_level = "trusted"`},
		{".gemini/antigravity-cli/settings.json", dir},
	} {
		raw, err := os.ReadFile(filepath.Join(home, tc.rel)) //nolint:gosec // reads temp config written by test
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), tc.want) {
			t.Errorf("%s missing %q:\n%s", tc.rel, tc.want, raw)
		}
	}
}

func TestBuiltinAndCustomAgentSpecs(t *testing.T) {
	names := agents.AvailableNames(nil)
	for _, want := range []string{"agy", "claude", "codex", "copilot", "pi"} {
		if !slices.Contains(names, want) {
			t.Errorf("AvailableNames() = %v, missing %q", names, want)
		}
	}

	piSpec, ok := agents.ResolveSpec("pi", nil)
	if !ok {
		t.Fatal("ResolveSpec(pi) returned not found")
	}
	if got := agents.CommandForSpec(piSpec, []string{"--fast"}); !slices.Equal(got, []string{"pi", "--fast"}) {
		t.Errorf("CommandForSpec(pi) = %v", got)
	}
	if got := agents.PromptArgsForSpec(piSpec, "fix bug"); !slices.Equal(got, []string{"fix bug"}) {
		t.Errorf("PromptArgsForSpec(pi) = %v", got)
	}

	custom := map[string]agents.Spec{
		"aider": {Command: "aider", Args: []string{"--yes"}, PromptFlag: "--message"},
	}
	spec, ok := agents.ResolveSpec("aider", custom)
	if !ok {
		t.Fatal("ResolveSpec(aider) returned not found")
	}
	if got := agents.CommandForSpec(spec, []string{"--model", "sonnet"}); !slices.Equal(got, []string{"aider", "--yes", "--model", "sonnet"}) {
		t.Errorf("CommandForSpec(aider) = %v", got)
	}
	if got := agents.PromptArgsForSpec(spec, "refactor"); !slices.Equal(got, []string{"--message", "refactor"}) {
		t.Errorf("PromptArgsForSpec(aider) = %v", got)
	}
}

func TestResolveSpecCanClearOrInheritBuiltinPromptFlag(t *testing.T) {
	inherited, ok := agents.ResolveSpec("claude", map[string]agents.Spec{
		"claude": {Args: []string{"--model", "sonnet"}},
	})
	if !ok || inherited.PromptFlag != "--" {
		t.Fatalf("inherited claude spec = %+v (ok=%v), want PromptFlag '--'", inherited, ok)
	}

	cleared, ok := agents.ResolveSpec("claude", map[string]agents.Spec{
		"claude": {ClearPromptFlag: true},
	})
	if !ok || cleared.PromptFlag != "" {
		t.Fatalf("cleared claude spec = %+v (ok=%v), want empty PromptFlag", cleared, ok)
	}
	if got := agents.PromptArgsForSpec(cleared, "fix bug"); !slices.Equal(got, []string{"fix bug"}) {
		t.Errorf("PromptArgsForSpec(cleared) = %v, want [fix bug]", got)
	}
}

func TestTrustFolderHandlesEmptyAntigravitySettingsAndMissingFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	dir := t.TempDir()
	// Missing settings.json is left absent.
	if err := agents.TrustFolder(home, dir); err != nil {
		t.Fatalf("TrustFolder with missing configs: %v", err)
	}
	settingsPath := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	if _, err := os.Stat(settingsPath); err == nil {
		t.Fatal("TrustFolder created missing Antigravity settings.json")
	}

	// Pre-created empty JSON object {} receives trustedWorkspaces.
	writeFile(t, home, ".gemini/antigravity-cli/settings.json", "{}\n")
	if err := agents.TrustFolder(home, dir); err != nil {
		t.Fatalf("TrustFolder with {} settings.json: %v", err)
	}
	raw, err := os.ReadFile(settingsPath) //nolint:gosec // reads temp settings written by test
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"trustedWorkspaces"`) || !strings.Contains(string(raw), dir) {
		t.Errorf("settings.json missing trustedWorkspaces entry for %s:\n%s", dir, raw)
	}
}
