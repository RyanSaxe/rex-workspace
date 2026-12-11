package worktree_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RyanSaxe/rex-workspace/worktree"
)

func initTestRepo(t *testing.T, dir string) {
	t.Helper()
	for _, v := range worktree.GitHookEnv {
		t.Setenv(v, "")
		_ = os.Unsetenv(v)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.hooksPath=/dev/null", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if _, err := worktree.Git(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
}

func writeTestFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRepoSlug(t *testing.T) {
	cases := map[string]string{
		"git@github.com:RyanSaxe/rex-workspace.git":    "RyanSaxe/rex-workspace",
		"https://github.com/RyanSaxe/rex-workspace":    "RyanSaxe/rex-workspace",
		"https://github.com/org/my-repo.git/":          "org/my-repo",
		"":                                             "local/myproj",
		"not-a-valid-remote-url-without-owner-or-path": "local/myproj",
	}
	for url, want := range cases {
		if got := worktree.RepoSlug(url, "myproj"); got != want {
			t.Errorf("RepoSlug(%q) = %q, want %q", url, got, want)
		}
	}
}

func seedFilesRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	initTestRepo(t, repo)
	writeTestFile(t, repo, ".gitignore", ".env\nbuild/\n")
	writeTestFile(t, repo, "main.go", "package main\nfunc main() {}\n")
	writeTestFile(t, repo, ".hidden/cfg.toml", "x = 1\n")
	writeTestFile(t, repo, ".env", "SECRET=1\n")
	writeTestFile(t, repo, "build/out.txt", "compiled\n")
	if err := os.Symlink(".env", filepath.Join(repo, "build", "env.link")); err != nil {
		t.Fatal(err)
	}
	if _, err := worktree.Git(repo, "add", ".gitignore", "main.go", ".hidden/cfg.toml"); err != nil {
		t.Fatal(err)
	}
	if _, err := worktree.Git(repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.hooksPath=/dev/null", "commit", "-q", "-m", "add files"); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestListFilesModesAndBranch(t *testing.T) {
	repo := seedFilesRepo(t)
	normal, err := worktree.ListFiles(repo, worktree.FilesNormal)
	if err != nil || !slices.Equal(normal, []string{"main.go"}) {
		t.Errorf("FilesNormal = %v (%v), want [main.go]", normal, err)
	}
	hidden, err := worktree.ListFiles(repo, worktree.FilesHidden)
	if err != nil || !slices.Contains(hidden, ".hidden/cfg.toml") {
		t.Errorf("FilesHidden = %v (%v)", hidden, err)
	}
	ignored, err := worktree.ListFiles(repo, worktree.FilesIgnored)
	if err != nil || !slices.Contains(ignored, ".env") {
		t.Errorf("FilesIgnored = %v (%v)", ignored, err)
	}
	if worktree.Branch(repo) != "main" || worktree.DefaultBranch(repo) != "main" {
		t.Errorf("Branch=%q DefaultBranch=%q, want main", worktree.Branch(repo), worktree.DefaultBranch(repo))
	}
}

func TestCopyIgnoredAndDirty(t *testing.T) {
	repo := seedFilesRepo(t)
	dst := t.TempDir()
	if err := worktree.CopyIgnored(repo, dst); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dst, ".env")) //nolint:gosec // reads temp file copied by test
	if err != nil || string(raw) != "SECRET=1\n" {
		t.Errorf("copied .env = %q (%v)", raw, err)
	}
	target, err := os.Readlink(filepath.Join(dst, "build", "env.link"))
	if err != nil || target != ".env" {
		t.Errorf("copied symlink target = %q (%v), want .env", target, err)
	}
	writeTestFile(t, repo, "dirty.txt", "untracked\n")
	dirty, err := worktree.ListDirty(repo)
	if err != nil || !slices.Contains(dirty, "dirty.txt") {
		t.Errorf("ListDirty = %v (%v), want dirty.txt", dirty, err)
	}
}

func TestTreeAndHighlightAndDiscoverRepos(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "demo")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	initTestRepo(t, repo)
	writeTestFile(t, repo, "cmd/app.go", "package main\nfunc main() {}\n")
	writeTestFile(t, repo, "README.md", "# Demo\n")
	writeTestFile(t, repo, ".secret", "skip\n")

	tree := worktree.Tree(repo, 2, 25)
	if !strings.Contains(tree, "cmd/") || !strings.Contains(tree, "app.go") || strings.Contains(tree, ".secret") {
		t.Errorf("unexpected Tree output:\n%s", tree)
	}

	hl, err := worktree.HighlightFile(filepath.Join(repo, "cmd", "app.go"), 50, "terminal16")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hl, "1 │") || !strings.Contains(hl, "package") {
		t.Errorf("unexpected HighlightFile output:\n%s", hl)
	}

	repos := worktree.DiscoverRepos([]string{root})
	if len(repos) != 1 || repos[0] != repo {
		t.Errorf("DiscoverRepos = %v, want [%s]", repos, repo)
	}
}
