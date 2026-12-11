package worktree_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/RyanSaxe/rex-workspace/worktree"
)

func onPath(t *testing.T, name, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { //nolint:gosec // test writes executable shim to temp PATH
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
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

func TestDeleteBranchChecksGitHubForSquashMerges(t *testing.T) {
	for _, tc := range []struct {
		name, gh string
		force    bool
		deleted  bool
	}{
		{"merged PR", "echo MERGED", false, true},
		{"open PR", "echo OPEN", false, false},
		{"no PR", "exit 1", false, false},
		{"forced", "exit 1", true, true},
	} {
		repo := t.TempDir()
		initRepo(t, repo)
		for _, args := range [][]string{
			{"checkout", "-q", "-b", "feature"},
			{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.hooksPath=/dev/null", "commit", "-q", "--allow-empty", "-m", "work"},
			{"checkout", "-q", "main"},
		} {
			if _, err := worktree.Git(repo, args...); err != nil {
				t.Fatal(err)
			}
		}
		onPath(t, "gh", tc.gh)
		err := worktree.DeleteBranch(repo, "feature", tc.force)
		_, missing := worktree.Git(repo, "rev-parse", "--verify", "-q", "refs/heads/feature")
		if deleted := missing != nil; deleted != tc.deleted || (err == nil) != tc.deleted {
			t.Errorf("%s: deleted=%v (%v), want %v", tc.name, deleted, err, tc.deleted)
		}
	}
}

func TestResolveAndIsWorktree(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	initRepo(t, repo)
	main, err := worktree.MainCheckout(repo)
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Base(main)
	wt := filepath.Join(root, project, "fix-bug")
	if _, err := worktree.Git(main, "worktree", "add", "-q", "-b", "fix-bug", wt); err != nil {
		t.Fatal(err)
	}
	if !worktree.IsWorktree(root, wt) {
		t.Errorf("IsWorktree(%s) = false, want true", wt)
	}
	got, err := worktree.Resolve(root, main, "fix-bug")
	if err != nil || got != wt {
		t.Errorf("Resolve(fix-bug) = %q (%v), want %q", got, err, wt)
	}
}
