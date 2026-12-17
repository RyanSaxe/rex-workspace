package pickers_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/RyanSaxe/rex-workspace/pickers"
	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	tea "github.com/charmbracelet/bubbletea"
)

type fakeSenderBackend struct {
	rex.Backend
	snap    rex.Snapshot
	capture string
	sent    []string
	focused []string
	killed  []string
}

func (f *fakeSenderBackend) Snapshot() (rex.Snapshot, error) { return f.snap, nil }

func (f *fakeSenderBackend) Capture(rex.Pane) (string, error) { return f.capture, nil }

func (f *fakeSenderBackend) Focus(p rex.Pane) error {
	f.focused = append(f.focused, p.ID)
	return nil
}

func (f *fakeSenderBackend) Kill(p rex.Place) error {
	f.killed = append(f.killed, p.Label)
	return nil
}

func (f *fakeSenderBackend) Send(p rex.Pane, text string, _ bool, _ time.Duration) error {
	f.sent = append(f.sent, p.ID+":"+text)
	return nil
}

func mustLoadRow(t *testing.T, p popup.Popup, tab int) popup.Row {
	t.Helper()
	rows, err := p.Load(tab, nil)
	if err != nil || len(rows) != 1 {
		t.Fatalf("Load(%d) = %+v (%v), want 1 row", tab, rows, err)
	}
	return rows[0]
}

func TestAgentsSortedByRecencyAndOmitsClaudeCode(t *testing.T) {
	now := time.Now()
	b := &fakeSenderBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "demo"}},
			Panes: []rex.Pane{
				{Session: "s1", Label: "demo", ID: "old-blocked", Title: "older", App: "claude-code", Status: rex.Blocked, Updated: now.Add(-10 * time.Minute)},
				{Session: "s1", Label: "demo", ID: "new-working", Title: "newer", App: "codex", Status: rex.Working, Updated: now.Add(-1 * time.Minute)},
			},
		},
	}
	p := pickers.Agents(b, pickers.Options{Home: t.TempDir()})
	rows, err := p.Load(0, nil)
	if err != nil || len(rows) != 2 {
		t.Fatalf("Load = %+v (%v)", rows, err)
	}
	if rows[0].Title != "newer" || rows[1].Title != "older" {
		t.Fatalf("agent order = [%s, %s], want newest first [newer, older]", rows[0].Title, rows[1].Title)
	}
	if strings.Contains(rows[1].Detail, "claude-code") {
		t.Errorf("claude-code should be omitted from Detail: %q", rows[1].Detail)
	}
	if !strings.Contains(rows[0].Detail, "codex") {
		t.Errorf("non-claude app should appear in Detail: %q", rows[0].Detail)
	}
}

func TestAgentsReplySendsMessageInline(t *testing.T) {
	b := &fakeSenderBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "demo"}},
			Panes: []rex.Pane{{
				Session: "s1", Label: "demo", ID: "b1", Title: "reviewer",
				App: "claude", Status: rex.Blocked,
			}},
		},
		capture: "Proceed with refactor? [y/n]\n",
	}

	p := pickers.Agents(b, pickers.Options{Home: t.TempDir()})
	m := popup.New(p, nil)
	m = popup.Drain(m, m.Init())
	m = popup.Drain(m, func() tea.Msg { return tea.WindowSizeMsg{Width: 90, Height: 24} })

	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = popup.Drain(m, cmd)
	for _, r := range "yes, ship it" {
		m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = popup.Drain(m, cmd)
	}
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_ = popup.Drain(m, cmd)

	if len(b.sent) != 1 || b.sent[0] != "b1:yes, ship it" {
		t.Fatalf("sent = %v, want [b1:yes, ship it]", b.sent)
	}
}

func TestSessionsCloseRequiresConfirmation(t *testing.T) {
	b := &fakeSenderBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "demo"}},
			Panes:    []rex.Pane{{Session: "s1", Label: "demo", ID: "p1", Program: "nvim", Landing: true, Status: rex.Open}},
		},
	}
	p := pickers.Sessions(b, pickers.Options{Home: t.TempDir()})
	row := mustLoadRow(t, p, 0)
	if row.Tag.Value() != "nvim" {
		t.Fatalf("session tag = %q, want nvim", row.Tag.Value())
	}
	m := popup.New(p, nil)
	m = popup.Drain(m, m.Init())
	m = popup.Drain(m, func() tea.Msg { return tea.WindowSizeMsg{Width: 90, Height: 24} })

	// Ctrl+X followed by Enter (empty/N) must not kill the session.
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	m = popup.Drain(m, cmd)
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = popup.Drain(m, cmd)
	if len(b.killed) != 0 {
		t.Fatalf("session killed without confirmation: %v", b.killed)
	}

	// Ctrl+X followed by 'y' + Enter kills the session.
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	m = popup.Drain(m, cmd)
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = popup.Drain(m, cmd)
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_ = popup.Drain(m, cmd)
	if len(b.killed) != 1 || b.killed[0] != "demo" {
		t.Fatalf("killed = %v, want [demo]", b.killed)
	}
}

func TestFilesTagsGitChanges(t *testing.T) {
	for _, v := range worktree.GitHookEnv {
		t.Setenv(v, "")
		_ = os.Unsetenv(v)
	}
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.hooksPath=/dev/null", "commit", "-q", "--allow-empty", "-m", "seed"},
	} {
		if _, err := worktree.Git(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fp := pickers.Files(&fakeSenderBackend{}, dir, pickers.Options{Home: t.TempDir()})
	row := mustLoadRow(t, fp, 0)
	if row.Tag.Value() != "new" || row.Qualifier == "" {
		t.Fatalf("file row tag=%q qualifier=%q, want tag=new and non-empty age", row.Tag.Value(), row.Qualifier)
	}
}

func TestKeysLoadsDefaultTSV(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	rexDir := filepath.Join(xdg, "rex")
	if err := os.MkdirAll(rexDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rexDir, "default-keys.tsv"), []byte("cmd+t\tNew Tab\tclient.tab.new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	kp := pickers.Keys(&fakeSenderBackend{})
	kRow := mustLoadRow(t, kp, 0)
	if !strings.Contains(kRow.Title, "cmd+t") || kRow.Tag.Value() != "Rex" {
		t.Fatalf("keys row = %+v, want cmd+t tagged Rex", kRow)
	}
}

func TestGoCanBeExtendedWithCustomTabViaCombine(t *testing.T) {
	b := &fakeSenderBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "demo"}},
			Panes:    []rex.Pane{{Session: "s1", Label: "demo", ID: "b1", Title: "agent-1", Status: rex.Working}},
		},
		capture: "working...\n",
	}
	custom := popup.Popup{
		Noun: "questions",
		Tabs: []popup.Tab{{Name: "Questions", Empty: "No pending questions."}},
		Load: func(int, func([]popup.Row)) ([]popup.Row, error) {
			return []popup.Row{{ID: "q1", Title: "Ship v0.1?", Data: "question-1"}}, nil
		},
		Fetch: func(r popup.Row) (any, error) { return "preview:" + r.Data.(string), nil },
	}

	extended := popup.Combine(pickers.Go(b, pickers.Options{Home: t.TempDir()}, pickers.TabAgents), custom)
	if len(extended.Tabs) != 5 || extended.Start != pickers.TabAgents || extended.Tabs[4].Name != "Questions" {
		t.Fatalf("extended Go = %d tabs, start=%d", len(extended.Tabs), extended.Start)
	}
	qRow := mustLoadRow(t, extended, 4)
	if prev, err := extended.Fetch(qRow); err != nil || prev != "preview:question-1" {
		t.Fatalf("Questions preview = %#v (%v)", prev, err)
	}
	agRow := mustLoadRow(t, extended, pickers.TabAgents)
	if prev, err := extended.Fetch(agRow); err != nil || !strings.Contains(string(prev.(popup.Screen)), "working...") {
		t.Fatalf("Agents preview = %#v (%v)", prev, err)
	}
}

func TestWorktreesEmptyMessageUsesConfiguredRoot(t *testing.T) {
	home := t.TempDir()
	custom := filepath.Join(home, "wt")
	p := pickers.Worktrees(&fakeSenderBackend{}, pickers.Options{Home: home, WorktreeRoot: custom})
	if p.Tabs[0].Empty != "No worktrees under ~/wt." {
		t.Fatalf("empty message = %q, want %q", p.Tabs[0].Empty, "No worktrees under ~/wt.")
	}
}

func TestFoldersSkipsLibraryAndMediaDirs(t *testing.T) {
	home := t.TempDir()
	for _, rel := range []string{
		"Library/Caches/nested/.git",
		"Applications/SomeApp/.git",
		"Movies/clip/.git",
		"generic/dotfiles/.git",
	} {
		if err := os.MkdirAll(filepath.Join(home, rel), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	p := pickers.Folders(&fakeSenderBackend{}, pickers.Options{Home: home})
	rows, err := p.Load(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Title != "dotfiles" {
		t.Fatalf("Folders rows = %+v, want only [dotfiles]", rows)
	}
}
