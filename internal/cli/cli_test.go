package cli_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/RyanSaxe/rex-workspace/internal/cli"
	"github.com/RyanSaxe/rex-workspace/layout"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
)

type recorder struct {
	rex.Backend
	snapshot rex.Snapshot
	made     []madePlace
	tabs     [][]string
}

type madePlace struct {
	label, in, dir string
	panes          []layout.Pane
}

func (r *recorder) Snapshot() (rex.Snapshot, error) { return r.snapshot, nil }
func (r *recorder) Inside() bool                    { return true }
func (r *recorder) Create(label, dir string, panes []layout.Pane) (rex.Place, error) {
	r.made = append(r.made, madePlace{label: label, dir: dir, panes: panes})
	return rex.Place{Label: label, Session: "s:" + label, Whole: true}, nil
}

func (r *recorder) CreateTab(session, name, dir string, panes []layout.Pane) (rex.Place, error) {
	r.made = append(r.made, madePlace{label: name, in: session, dir: dir, panes: panes})
	return rex.Place{Label: name, Session: session, Tab: "w:" + name, Named: name != ""}, nil
}

func (r *recorder) Tab(p rex.Place, dir string, args ...string) (rex.Place, error) {
	r.tabs = append(r.tabs, append([]string{p.Label, dir}, args...))
	return rex.Place{Label: p.Label, Session: p.Session, Tab: "w:new", Named: p.Named}, nil
}

func initRepo(t *testing.T, dir string) {
	t.Helper()
	for _, v := range worktree.GitHookEnv {
		t.Setenv(v, "")
		_ = os.Unsetenv(v)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.hooksPath=/dev/null", "commit", "-q", "--allow-empty", "-m", "base"},
	} {
		if _, err := worktree.Git(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNewCreatesWorktreeAndStartsAgent(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	if err := os.MkdirAll(cfgDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("agent = \"claude\"\nopen_as = \"tab\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	initRepo(t, repo)
	t.Chdir(repo)

	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: filepath.Join(cfgDir, "layouts"), Worktrees: filepath.Join(home, "worktrees")}
	rec := &recorder{}
	err := cli.Run(env, []string{"new", "fix-login", "--prompt", "fix redirect", "--", "--effort", "high"}, func(string) rex.Backend { return rec })
	if err != nil {
		t.Fatalf("rws new failed: %v", err)
	}
	if len(rec.made) != 2 {
		t.Fatalf("made %d places, want 2 (project session + worktree tab): %+v", len(rec.made), rec.made)
	}
	wantRun := "claude --effort high -- 'fix redirect'"
	if got := rec.made[1].panes[0].Run; got != wantRun {
		t.Errorf("agent pane runs %q, want %q", got, wantRun)
	}
}

func TestTabRunsCommandInExistingPlace(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	initRepo(t, repo)
	realRepo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	label := worktree.LabelFor(realRepo, home)
	rec := &recorder{
		snapshot: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s:repo", Label: label}},
			Panes:    []rex.Pane{{Session: "s:repo", Label: label, ID: "b1", Tab: "w1", Focused: true, Landing: true}},
		},
	}
	env := cli.Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	if err := cli.Run(env, []string{"tab", realRepo, "--", "htop"}, func(string) rex.Backend { return rec }); err != nil {
		t.Fatalf("rws tab failed: %v", err)
	}
	if len(rec.tabs) != 1 || !slices.Equal(rec.tabs[0], []string{label, realRepo, "htop"}) {
		t.Errorf("tabs = %v, want [[%s %s htop]]", rec.tabs, label, realRepo)
	}
}
