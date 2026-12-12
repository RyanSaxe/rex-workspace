package layout_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RyanSaxe/rex-workspace/layout"
)

var builtins = map[string]string{"agent": "[[pane]]\nrun = \"{agent} {prompt}\"\nfocus = true\n\n[[pane]]\nsize = 35\n"}

func TestLoadFillsPlaceholders(t *testing.T) {
	vars := map[string][]string{"{agent}": {"codex", "-m", "gpt-6.1-sol"}, "{prompt}": {"fix the 'bug'"}}
	panes, err := layout.Load(t.TempDir(), "agent", builtins, vars)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := panes[0].Run, `codex -m gpt-6.1-sol 'fix the '\''bug'\'''`; got != want || !panes[0].Focus {
		t.Errorf("first pane runs %s (focus %v), want %s, focused", got, panes[0].Focus, want)
	}
	if p := panes[1]; p.Split != "right" || p.Size != 35 || p.Run != "" {
		t.Errorf("second pane is %+v, want an empty pane split right at 35", p)
	}
}

func TestAFileReplacesABuiltin(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "agent.toml"), []byte("[[pane]]\nrun = \"codex\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	panes, err := layout.Load(dir, "agent", builtins, nil)
	if err != nil || len(panes) != 1 || panes[0].Run != "codex" {
		t.Errorf("got %+v, %v, want the file's one codex pane", panes, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.toml"), []byte("[[pane]]\nrun = \"x\"\nwidth = 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := layout.Load(dir, "bad", builtins, nil); err == nil {
		t.Error("a layout with an unknown key loaded")
	}
}

// An agent starts when its command is typed into the pane's zsh, so a
// prompt zsh reads back differently starts the agent on other words, or runs
// part of the prompt as a command.
func TestZshReadsQuotedWordsBackUnchanged(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	for _, word := range []string{
		"plain-word_1.2", "fix the 'bug' now", `say "hi" & don't stop`, "$(touch pwned) `id` $HOME",
		"=ls", "~/notes", "a;b|c>d", "two\nlines", "",
	} {
		out, err := exec.Command(zsh, "-f", "-c", "printf %s "+layout.Quote(word)).Output() //nolint:gosec // test verifies shell quoting against local zsh
		if err != nil || string(out) != word {
			t.Errorf("zsh read %q back as %q (%v)", word, out, err)
		}
	}
}

// An agent's flags can include an empty value, which must stay a word, or
// the next word takes its place.
func TestZshReadsALineBackAsItsWords(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	out, err := exec.Command(zsh, "-f", "-c", `printf '[%s]' `+layout.Line([]string{"--append-system-prompt", "", "fix it"})).Output() //nolint:gosec // test verifies shell quoting against local zsh
	if want := "[--append-system-prompt][][fix it]"; err != nil || string(out) != want {
		t.Errorf("zsh read the line back as %s (%v), want %s", out, err, want)
	}
}

func TestLoadValidatesPaneSize(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"neg":  "[[pane]]\nsize = -5\n",
		"full": "[[pane]]\nsize = 100\n",
		"over": "[[pane]]\nsize = 150\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".toml"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := layout.Load(dir, name, nil, nil); err == nil {
			t.Errorf("layout %s unexpectedly loaded with invalid size", name)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "valid.toml"), []byte("[[pane]]\nsize = 1\n\n[[pane]]\nsize = 99\n\n[[pane]]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	panes, err := layout.Load(dir, "valid", nil, nil)
	if err != nil {
		t.Fatalf("valid layout failed: %v", err)
	}
	if panes[0].Size != 1 || panes[1].Size != 99 || panes[2].Size != 50 {
		t.Errorf("sizes = [%d %d %d], want [1 99 50]", panes[0].Size, panes[1].Size, panes[2].Size)
	}
}

func TestLoadRejectsUnknownPlaceholderButAllowsShellBraces(t *testing.T) {
	dir := t.TempDir()
	vars := map[string][]string{
		"{agent}":  {"claude"},
		"{prompt}": {"support {branch} in templates"},
		"{dir}":    {"/tmp/repo"},
	}

	okLayout := "[[pane]]\nrun = \"{agent} {prompt}\"\n\n[[pane]]\nrun = \"echo ${HOME} {a,b} && awk '{print $1}' {dir}\"\n"
	if err := os.WriteFile(filepath.Join(dir, "shell.toml"), []byte(okLayout), 0o600); err != nil {
		t.Fatal(err)
	}
	panes, err := layout.Load(dir, "shell", nil, vars)
	if err != nil {
		t.Fatalf("shell layout unexpectedly failed: %v", err)
	}
	if !strings.Contains(panes[0].Run, "support {branch} in templates") {
		t.Errorf("prompt placeholder value altered: %q", panes[0].Run)
	}
	if !strings.Contains(panes[1].Run, "${HOME} {a,b}") || !strings.Contains(panes[1].Run, "awk '{print $1}'") {
		t.Errorf("shell braces altered: %q", panes[1].Run)
	}

	badLayout := "[[pane]]\nrun = \"echo {branch}\"\n"
	if err := os.WriteFile(filepath.Join(dir, "dev.toml"), []byte(badLayout), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = layout.Load(dir, "dev", nil, vars)
	if err == nil || !strings.Contains(err.Error(), "layout dev: unknown placeholder {branch}") {
		t.Errorf("dev layout err = %v, want 'layout dev: unknown placeholder {branch}'", err)
	}
}
