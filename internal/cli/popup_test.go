package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RyanSaxe/rex-workspace/layout"
	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
)

type stubBackend struct {
	rex.Backend
	snap    rex.Snapshot
	capture string
}

func (s *stubBackend) Snapshot() (rex.Snapshot, error) { return s.snap, nil }

func (s *stubBackend) Capture(rex.Pane) (string, error) { return s.capture, nil }
func (s *stubBackend) Create(string, string, []layout.Pane) (rex.Place, error) {
	return rex.Place{}, nil
}

func seedDemoRepo(t *testing.T) (home, proj string) {
	t.Helper()
	home = t.TempDir()
	proj = filepath.Join(home, "Projects", "demo")
	if err := os.MkdirAll(proj, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, v := range worktree.GitHookEnv {
		t.Setenv(v, "")
		_ = os.Unsetenv(v)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.hooksPath=/dev/null", "commit", "-q", "--allow-empty", "-m", "seed"},
	} {
		if _, err := worktree.Git(proj, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(proj, "hello world.go"), []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return home, proj
}

func mustLoadPopupOne(t *testing.T, p popup.Popup, tab int) popup.Row {
	t.Helper()
	rows, err := p.Load(tab, nil)
	if err != nil || len(rows) != 1 {
		t.Fatalf("Load(%d) = %+v (%v), want 1 row", tab, rows, err)
	}
	return rows[0]
}

func TestGoPopupLoadAndPreview(t *testing.T) {
	home, proj := seedDemoRepo(t)
	env := Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	cfg := Config{OpenAs: "tab", SyntaxTheme: "terminal16", ScanRoots: []string{filepath.Join(home, "Projects")}}
	b := &stubBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "Projects/demo"}},
			Panes:    []rex.Pane{{Session: "s1", Label: "Projects/demo", ID: "b1", Folder: proj, App: "claude", Status: rex.Working, Landing: true}},
		},
		capture: "agent output line\n",
	}

	gp := env.goPopup(b, cfg, goTabFolders)
	folderRow := mustLoadPopupOne(t, gp, goTabFolders)
	if folderRow.Title != "demo" || folderRow.Tag.Value() != "session" {
		t.Fatalf("open folder row = %+v, want demo tagged session", folderRow)
	}
	if prev, err := gp.Fetch(folderRow); err != nil || !strings.Contains(string(prev.(popup.Screen)), "agent output line") {
		t.Fatalf("Open folder preview = %#v (%v), want live pane capture", prev, err)
	}
	agentRow := mustLoadPopupOne(t, gp, goTabAgents)
	if agentPrev, err := gp.Fetch(agentRow); err != nil || !strings.Contains(string(agentPrev.(popup.Screen)), "agent output line") {
		t.Fatalf("Agent preview = %#v (%v)", agentPrev, err)
	}
}

func TestGoPopupClosedFolderShowsGitTreeSummary(t *testing.T) {
	home, _ := seedDemoRepo(t)
	env := Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	cfg := Config{OpenAs: "tab", SyntaxTheme: "terminal16", ScanRoots: []string{filepath.Join(home, "Projects")}}
	closedGP := env.goPopup(&stubBackend{}, cfg, goTabFolders)
	closedRow := mustLoadPopupOne(t, closedGP, goTabFolders)
	if closedPrev, err := closedGP.Fetch(closedRow); err != nil || !strings.Contains(closedPrev.(string), "hello world.go") {
		t.Fatalf("Closed folder preview = %#v (%v)", closedPrev, err)
	}
}

func TestAgentsTabUsesWorktreeTabLabel(t *testing.T) {
	home, proj := seedDemoRepo(t)
	env := Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	cfg := Config{OpenAs: "tab", SyntaxTheme: "terminal16"}
	tabBackend := &stubBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "repos/demo"}},
			Panes:    []rex.Pane{{Session: "s1", Label: "repos/demo", Tab: "w2", TabName: "demo/feat-osc", ID: "b2", Folder: proj, App: "claude", Status: rex.Working}},
		},
	}
	tabRows, err := env.goPopup(tabBackend, cfg, goTabAgents).Load(goTabAgents, nil)
	if err != nil || len(tabRows) != 1 || tabRows[0].Title != "demo/feat-osc" || !strings.Contains(tabRows[0].Detail, "demo/feat-osc") {
		t.Fatalf("tab-mode agent row = %+v (%v), want Title/Detail with demo/feat-osc", tabRows, err)
	}
}

func TestAgentsTabExcludesFolderActions(t *testing.T) {
	home, proj := seedDemoRepo(t)
	env := Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	b := &stubBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "demo"}},
			Panes:    []rex.Pane{{Session: "s1", Label: "demo", ID: "b1", Folder: proj, App: "claude", Status: rex.Working}},
		},
	}
	gp := env.goPopup(b, Config{OpenAs: "tab"}, goTabAgents)
	rows, err := gp.Load(goTabAgents, nil)
	if err != nil || len(rows) != 1 {
		t.Fatalf("Load(goTabAgents) = %+v (%v)", rows, err)
	}
	for _, a := range gp.Actions {
		if a.Key != "enter" && a.Key != "ctrl+s" && a.When != nil && a.When(goTabAgents, rows[0]) {
			t.Errorf("Agents tab unexpectedly enables action %q (%s)", a.Key, a.Help)
		}
	}
}

func TestFilesPopupPreviewAndCustomCommand(t *testing.T) {
	home, proj := seedDemoRepo(t)
	env := Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	cfg := Config{OpenAs: "tab", SyntaxTheme: "terminal16"}
	b := &stubBackend{}

	fp := env.filesPopup(b, cfg, proj)
	fileRows, err := fp.Load(0, nil)
	if err != nil || len(fileRows) != 1 || fileRows[0].Title != "hello world.go" {
		t.Fatalf("Files tab rows = %+v (%v)", fileRows, err)
	}
	hlPrev, err := fp.Fetch(fileRows[0])
	if err != nil || !strings.Contains(hlPrev.(string), "package") {
		t.Fatalf("Chroma file preview = %#v (%v)", hlPrev, err)
	}

	cfg.FilePreview = "head -n 1 {file}"
	customPrev, err := env.filesPopup(b, cfg, proj).Fetch(fileRows[0])
	if err != nil || strings.TrimSpace(customPrev.(string)) != "package main" {
		t.Fatalf("Custom file_preview = %#v (%v)", customPrev, err)
	}
}
