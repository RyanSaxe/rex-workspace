package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestInitWritesConfigLuaAndSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	env := cli.Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	if err := cli.Run(env, []string{"init", "--skill"}, func(string) rex.Backend { return &recorder{} }); err != nil {
		t.Fatalf("rws init --skill failed: %v", err)
	}
	for _, rel := range []string{
		".config/rws/config.toml",
		".config/rex/rws.lua",
		".agents/skills/rws/SKILL.md",
	} {
		data, err := os.ReadFile(filepath.Join(home, rel)) //nolint:gosec // reads file created by rws init in temp home
		if err != nil || len(data) == 0 {
			t.Errorf("expected non-empty %s: err=%v", rel, err)
		}
	}
}

func TestCustomAgentAndWorktreeRootConfig(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	if err := os.MkdirAll(cfgDir, 0o750); err != nil {
		t.Fatal(err)
	}
	customRoot := filepath.Join(home, "custom-wts")
	cfg := `agent = "mybot"
open_as = "session"
worktree_root = "` + customRoot + `"

[agents.mybot]
command = "mybot-cli"
args = ["--auto"]
prompt_flag = "-p"
`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	initRepo(t, repo)
	t.Chdir(repo)

	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: filepath.Join(cfgDir, "layouts"), Worktrees: filepath.Join(home, "worktrees")}
	rec := &recorder{}
	if err := cli.Run(env, []string{"new", "feat-1", "--prompt", "ship it"}, func(string) rex.Backend { return rec }); err != nil {
		t.Fatalf("rws new with custom agent failed: %v", err)
	}
	if len(rec.made) != 1 {
		t.Fatalf("expected 1 session place, got %d", len(rec.made))
	}
	if want := "mybot-cli --auto -p 'ship it'"; rec.made[0].panes[0].Run != want {
		t.Errorf("pane command = %q, want %q", rec.made[0].panes[0].Run, want)
	}
	if filepath.Dir(filepath.Dir(rec.made[0].dir)) != customRoot {
		t.Errorf("worktree created at %s, want under %s", rec.made[0].dir, customRoot)
	}
}

func TestInitRespectsXDGConfigDirAndFlagValidation(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg-cfg")
	customRws := filepath.Join(t.TempDir(), "custom-rws")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	env := cli.Env{Home: home, ConfigDir: customRws, LayoutsDir: filepath.Join(customRws, "layouts"), Worktrees: filepath.Join(home, "worktrees")}

	stdout := captureStdout(t, func() {
		if err := cli.Run(env, []string{"init", "--skill"}, func(string) rex.Backend { return &recorder{} }); err != nil {
			t.Fatalf("rws init failed: %v", err)
		}
	})
	if _, err := os.Stat(filepath.Join(xdg, "rex", "rws.lua")); err != nil {
		t.Errorf("rws.lua not written under XDG_CONFIG_HOME/rex: %v", err)
	}
	if _, err := os.Stat(filepath.Join(customRws, "config.toml")); err != nil {
		t.Errorf("config.toml not written under RWS_CONFIG_DIR: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(customRws), "rex", "rws.lua")); err == nil {
		t.Errorf("rws.lua leaked beside RWS_CONFIG_DIR instead of XDG_CONFIG_HOME/rex")
	}
	wantSkill := filepath.Join(home, ".agents", "skills", "rws", "SKILL.md")
	if !strings.Contains(stdout, "wrote "+wantSkill) {
		t.Errorf("init --skill output missing expanded skill path %q:\n%s", wantSkill, stdout)
	}
	for _, args := range [][]string{
		{"ls", "--host", "gpu", "--all"},
		{"agents", "--host", "gpu", "--all"},
		{"new", "wt", "--sync", "dirty"},
	} {
		if err := cli.Run(env, args, func(string) rex.Backend { return &recorder{} }); err == nil {
			t.Errorf("rws %v unexpectedly succeeded", args)
		}
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = orig }()
	fn()
	_ = w.Close()
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String()
}

func TestOpenRejectsFile(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	file := filepath.Join(repo, "README.md")
	if err := os.WriteFile(file, []byte("hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := cli.Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	if err := cli.Run(env, []string{"open", file}, func(string) rex.Backend { return &recorder{} }); err == nil || !strings.Contains(err.Error(), "is not a folder") {
		t.Errorf("rws open FILE = %v, want 'is not a folder'", err)
	}
}

func TestHelpRespectsDoubleDash(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	if err := os.MkdirAll(cfgDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("agent = \"claude\"\nopen_as = \"session\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	initRepo(t, repo)
	realRepo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)

	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: filepath.Join(cfgDir, "layouts"), Worktrees: filepath.Join(home, "worktrees")}
	label := worktree.LabelFor(realRepo, home)
	tabRec := &recorder{
		snapshot: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s:repo", Label: label}},
			Panes:    []rex.Pane{{Session: "s:repo", Label: label, ID: "b1", Tab: "w1", Focused: true, Landing: true}},
		},
	}
	if err := cli.Run(env, []string{"tab", realRepo, "--", "echo", "--help"}, func(string) rex.Backend { return tabRec }); err != nil {
		t.Fatalf("rws tab -- echo --help failed: %v", err)
	}
	if len(tabRec.tabs) != 1 || !slices.Equal(tabRec.tabs[0], []string{label, realRepo, "echo", "--help"}) {
		t.Errorf("tab args = %v, want [[%s %s echo --help]]", tabRec.tabs, label, realRepo)
	}

	newRec := &recorder{}
	if err := cli.Run(env, []string{"new", "foo", "--", "--help"}, func(string) rex.Backend { return newRec }); err != nil {
		t.Fatalf("rws new -- --help failed: %v", err)
	}
	if len(newRec.made) != 1 || newRec.made[0].panes[0].Run != "claude --help" {
		t.Errorf("new pane run = %+v, want 'claude --help'", newRec.made)
	}
}

func TestSendForwardsHelpTextAfterTarget(t *testing.T) {
	home := t.TempDir()
	env := cli.Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	bin := t.TempDir()
	sentLog := filepath.Join(bin, "sent")
	rexShim := `#!/bin/sh
if [ "$2" = "do" ] && [ "$3" = "-" ]; then
  cat >/dev/null
  printf '{"sessions":[{"id":"s1","label":"demo"}],"panes":[{"session":"s1","label":"demo","id":"block:1","status":"idle","updated":"2026-12-12T00:00:00Z","shown":{}}]}\n'
  exit 0
fi
if [ "$2" = "host" ] && [ "$3" = "ls" ]; then
  printf '{"hosts":[]}\n'
  exit 0
fi
echo "$*" >> ` + sentLog + "\n"
	if err := os.WriteFile(filepath.Join(bin, "rex"), []byte(rexShim), 0o700); err != nil { //nolint:gosec // test writes executable rex shim in temp PATH
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := cli.Run(env, []string{"send", "local:demo", "--help"}, func(string) rex.Backend { return &recorder{} }); err != nil {
		t.Fatalf("rws send target --help failed: %v", err)
	}
	raw, err := os.ReadFile(sentLog) //nolint:gosec // reads temp test log
	if err != nil || !strings.Contains(string(raw), "-- --help") {
		t.Errorf("rws send did not forward --help as text (%v):\n%s", err, raw)
	}
}

func TestCustomLayoutRequiresConfiguredAgentUpfront(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	layoutsDir := filepath.Join(cfgDir, "layouts")
	if err := os.MkdirAll(layoutsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	customLayout := "[[pane]]\nrun = \"{agent} {prompt}\"\nfocus = true\n"
	if err := os.WriteFile(filepath.Join(layoutsDir, "pair.toml"), []byte(customLayout), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	initRepo(t, repo)
	t.Chdir(repo)

	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: layoutsDir, Worktrees: filepath.Join(home, "worktrees")}
	rec := &recorder{}
	if err := cli.Run(env, []string{"new", "no-agent", "--layout", "pair"}, func(string) rex.Backend { return rec }); err == nil || !strings.Contains(err.Error(), "no agent configured") {
		t.Fatalf("rws new --layout pair without agent = %v, want 'no agent configured'", err)
	}
	if len(rec.made) != 0 {
		t.Errorf("Rex places were created despite missing agent: %+v", rec.made)
	}
	if _, err := os.Stat(filepath.Join(env.Worktrees, filepath.Base(repo), "no-agent")); err == nil {
		t.Errorf("worktree directory was created despite upfront validation failure")
	}
}

func TestCustomLayoutExpandsTildeAndClearsPromptFlag(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	layoutsDir := filepath.Join(cfgDir, "layouts")
	if err := os.MkdirAll(layoutsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	customLayout := "[[pane]]\nrun = \"{agent} {prompt}\"\nfocus = true\n\n[[pane]]\nrun = \"{editor}\"\n"
	if err := os.WriteFile(filepath.Join(layoutsDir, "pair.toml"), []byte(customLayout), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := `agent = "claude"
open_as = "session"
editor = "~/bin/my-ed"

[agents.claude]
command = "~/bin/my-claude"
prompt_flag = ""
`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	initRepo(t, repo)
	t.Chdir(repo)

	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: layoutsDir, Worktrees: filepath.Join(home, "worktrees")}
	rec := &recorder{}
	if err := cli.Run(env, []string{"new", "with-pair", "--layout", "pair", "--prompt", "ship it"}, func(string) rex.Backend { return rec }); err != nil {
		t.Fatalf("rws new --layout pair with configured agent failed: %v", err)
	}
	if len(rec.made) != 1 || len(rec.made[0].panes) != 2 {
		t.Fatalf("made = %+v, want 1 place with 2 panes", rec.made)
	}
	wantAgent := filepath.Join(home, "bin", "my-claude") + " 'ship it'"
	if got := rec.made[0].panes[0].Run; got != wantAgent {
		t.Errorf("pane 0 = %q, want %q", got, wantAgent)
	}
	wantEd := filepath.Join(home, "bin", "my-ed")
	if got := rec.made[0].panes[1].Run; got != wantEd {
		t.Errorf("pane 1 = %q, want %q", got, wantEd)
	}
}

func TestPickNonTTYErrorsAndTabModeAgentTitles(t *testing.T) {
	home := t.TempDir()
	env := cli.Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}

	// Non-TTY `rws pick go` fails immediately instead of hanging.
	if err := cli.Run(env, []string{"pick", "go"}, func(string) rex.Backend { return &recorder{} }); err == nil || !strings.Contains(err.Error(), "interactive terminal") {
		t.Errorf("non-TTY rws pick go = %v, want interactive terminal error", err)
	}

	// Tab-mode worktree agents use their tab/place label as title instead of
	// repeating the parent session label.
	rec := &recorder{
		snapshot: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "repos/demo-app"}},
			Panes: []rex.Pane{
				{Session: "s1", Label: "repos/demo-app", Tab: "w1", TabName: "demo-app/feat-osc", ID: "b1", Folder: filepath.Join(home, "worktrees", "demo-app", "feat-osc"), App: "claude", Status: rex.Working},
				{Session: "s1", Label: "repos/demo-app", Tab: "w2", TabName: "demo-app/fix-bug", ID: "b2", Folder: filepath.Join(home, "worktrees", "demo-app", "fix-bug"), App: "codex", Status: rex.Idle},
			},
		},
	}
	out := captureStdout(t, func() {
		if err := cli.Run(env, []string{"pick", "agents", "--json"}, func(string) rex.Backend { return rec }); err != nil {
			t.Fatalf("rws pick agents --json failed: %v", err)
		}
	})
	var items []struct {
		Title    string `json:"title"`
		Subtitle string `json:"subtitle"`
	}
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatalf("invalid JSON %q: %v", out, err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2: %+v", len(items), items)
	}
	if items[0].Title != "demo-app/feat-osc" || !strings.Contains(items[0].Subtitle, "demo-app/feat-osc") {
		t.Errorf("item 0 = %+v, want demo-app/feat-osc", items[0])
	}
	if items[1].Title != "demo-app/fix-bug" || !strings.Contains(items[1].Subtitle, "demo-app/fix-bug") {
		t.Errorf("item 1 = %+v, want demo-app/fix-bug", items[1])
	}
}

func TestInvalidConfigFailsInListAndPickJSON(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	if err := os.MkdirAll(cfgDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("this is [broken toml\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: filepath.Join(cfgDir, "layouts"), Worktrees: filepath.Join(home, "worktrees")}
	for _, args := range [][]string{{"ls"}, {"pick", "go", "--json"}, {"pick", "worktrees", "--json"}} {
		if err := cli.Run(env, args, func(string) rex.Backend { return &recorder{} }); err == nil {
			t.Errorf("rws %v silently ignored invalid config.toml", args)
		}
	}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStrictConfigRejectsUnknownKeysAndInvalidLayout(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: filepath.Join(cfgDir, "layouts"), Worktrees: filepath.Join(home, "worktrees")}

	mustWriteFile(t, filepath.Join(cfgDir, "config.toml"), "open_as = \"tab\"\nunknown_setting = true\n")
	if err := cli.Run(env, []string{"ls"}, func(string) rex.Backend { return &recorder{} }); err == nil || !strings.Contains(err.Error(), "unknown_setting") {
		t.Errorf("unknown config key err = %v, want error naming unknown_setting", err)
	}

	mustWriteFile(t, filepath.Join(cfgDir, "config.toml"), "layout = \"missing\"\n")
	if err := cli.Run(env, []string{"ls"}, func(string) rex.Backend { return &recorder{} }); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("invalid config layout err = %v, want error naming missing", err)
	}
}

func TestConfigDefaultLayoutAndUnknownPlaceholderValidation(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	layoutsDir := filepath.Join(cfgDir, "layouts")
	mustWriteFile(t, filepath.Join(layoutsDir, "dev.toml"), "[[pane]]\nrun = \"echo {name}\"\nfocus = true\n")
	mustWriteFile(t, filepath.Join(layoutsDir, "badvar.toml"), "[[pane]]\nrun = \"echo {branch}\"\n")
	mustWriteFile(t, filepath.Join(cfgDir, "config.toml"), "layout = \"dev\"\nopen_as = \"session\"\n")

	repo := t.TempDir()
	initRepo(t, repo)
	t.Chdir(repo)
	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: layoutsDir, Worktrees: filepath.Join(home, "worktrees")}
	rec := &recorder{}

	if err := cli.Run(env, []string{"new", "feat-layout"}, func(string) rex.Backend { return rec }); err != nil {
		t.Fatalf("rws new with default config layout failed: %v", err)
	}
	if len(rec.made) != 1 || rec.made[0].panes[0].Run != "echo feat-layout" {
		t.Errorf("made = %+v, want pane running 'echo feat-layout'", rec.made)
	}

	if err := cli.Run(env, []string{"new", "bad-wt", "--layout", "badvar"}, func(string) rex.Backend { return rec }); err == nil || !strings.Contains(err.Error(), "unknown placeholder {branch}") {
		t.Errorf("bad placeholder err = %v, want 'unknown placeholder {branch}'", err)
	}
	if _, err := os.Stat(filepath.Join(env.Worktrees, filepath.Base(repo), "bad-wt")); err == nil {
		t.Errorf("worktree directory created despite unknown placeholder")
	}
}

func TestSubcommandHelp(t *testing.T) {
	home := t.TempDir()
	env := cli.Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	for _, args := range [][]string{{"new", "--help"}, {"new", "-h"}, {"help", "new"}} {
		out := captureStdout(t, func() {
			if err := cli.Run(env, args, func(string) rex.Backend { return &recorder{} }); err != nil {
				t.Fatalf("rws %v failed: %v", args, err)
			}
		})
		if !strings.Contains(out, "rws new -") || !strings.Contains(out, "--sync MODE") || !strings.Contains(out, "Examples:") {
			t.Errorf("rws %v output unexpected:\n%s", args, out)
		}
	}
}

func TestVersionAndPRValidation(t *testing.T) {
	home := t.TempDir()
	env := cli.Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), Worktrees: filepath.Join(home, "worktrees")}
	orig := cli.Version
	cli.Version = "1.2.3"
	t.Cleanup(func() { cli.Version = orig })

	for _, args := range [][]string{{"version"}, {"--version"}} {
		out := captureStdout(t, func() {
			if err := cli.Run(env, args, func(string) rex.Backend { return &recorder{} }); err != nil {
				t.Fatalf("rws %v failed: %v", args, err)
			}
		})
		if strings.TrimSpace(out) != "rws 1.2.3" {
			t.Errorf("rws %v = %q, want %q", args, out, "rws 1.2.3\n")
		}
	}

	t.Setenv("PATH", t.TempDir())
	for _, bad := range []string{"abc", "0", "-5", "#12", "+12", "012"} {
		err := cli.Run(env, []string{"pr", bad}, func(string) rex.Backend { return &recorder{} })
		if err == nil || !strings.Contains(err.Error(), "positive integer") {
			t.Errorf("rws pr %q = %v, want positive integer error", bad, err)
		}
	}
}

func TestRemoteNewPrintsHostAndPath(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "rws")
	layoutsDir := filepath.Join(cfgDir, "layouts")
	if err := os.MkdirAll(layoutsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutsDir, "shell.toml"), []byte("[[pane]]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("open_as = \"session\"\nlayout = \"shell\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	initRepo(t, repo)
	if _, err := worktree.Git(repo, "remote", "add", "origin", repo); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)

	remoteHome := t.TempDir()
	bin := t.TempDir()
	captureOut := filepath.Join(bin, "capture")
	rexShim := `#!/bin/sh
if [ "$1" = "--autostart=false" ]; then shift; fi
if [ "$1" = "-S" ]; then shift 2; fi
case "$1" in
new)
  name="$2"
  case "$name" in
  _rws_exec_*)
    while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do shift; done
    shift
    HOME=` + remoteHome + ` "$@" > ` + captureOut + ` 2>&1 || true
    printf '{"session_id":"session:exec-1","initial_windows":[{"window_id":"window:1","block_ids":["block:exec-1"]}]}'
    ;;
  *)
    printf '{"session_id":"session:wt-1","initial_windows":[{"window_id":"window:1","block_ids":["block:wt-1"]}]}'
    ;;
  esac
  ;;
wait)
  printf '{"exit_code":0}\n'
  ;;
capture)
  cat ` + captureOut + `
  ;;
do)
  cat >/dev/null
  printf '{"sessions":[],"panes":[]}\n'
  ;;
send|send-key|kill)
  exit 0
  ;;
esac`
	if err := os.WriteFile(filepath.Join(bin, "rex"), []byte(rexShim), 0o700); err != nil { //nolint:gosec // test writes executable rex shim in temp PATH
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	env := cli.Env{Home: home, ConfigDir: cfgDir, LayoutsDir: layoutsDir, Worktrees: filepath.Join(home, "worktrees")}
	stdout := captureStdout(t, func() {
		if err := cli.Run(env, []string{"new", "gpu-run", "--host", "gpu", "--sync", "none"}, func(string) rex.Backend { return &recorder{} }); err != nil {
			t.Fatalf("rws new --host gpu failed: %v", err)
		}
	})
	want := "gpu:" + filepath.Join(remoteHome, "worktrees", filepath.Base(repo), "gpu-run")
	if strings.TrimSpace(stdout) != want {
		t.Errorf("remote rws new stdout = %q, want %q", strings.TrimSpace(stdout), want)
	}
}
