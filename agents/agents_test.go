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
