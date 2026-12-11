// Package worktree manages git worktrees, ignored-file copying and branch
// cleanup under a shared worktrees root.
package worktree

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/RyanSaxe/rex-workspace/rex"
)

// GitHookEnv lists the environment variables git sets inside hooks, which
// callers should unset before running git commands on unrelated checkouts.
var GitHookEnv = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"}

// Info describes a single worktree under the worktree root.
type Info struct {
	Project string    `json:"project"`
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Branch  string    `json:"branch"`
	Dirty   bool      `json:"dirty"`
	State   string    `json:"state"`
	Updated time.Time `json:"updated"`
	Subject string    `json:"subject"`
}

// RunIn runs a local CLI program in dir and returns its trimmed stdout. On
// failure, any stderr output is included in the returned error.
func RunIn(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...) //nolint:gosec // callers invoke fixed local CLI binaries (git, gh, rex, etc.)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if msg := strings.TrimSpace(stderr.String()); err != nil && msg != "" {
		err = fmt.Errorf("%s: %s", name, msg)
	}
	return strings.TrimSpace(string(out)), err
}

// Git runs git -C dir args... and returns trimmed stdout.
func Git(dir string, args ...string) (string, error) {
	return RunIn("", "git", append([]string{"-C", dir}, args...)...)
}

// MainCheckout returns the repository's primary working tree, the directory
// worktrees copy ignored files from and are named after.
func MainCheckout(dir string) (string, error) {
	common, err := Git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.Dir(common), err
}

// CheckedOut returns the worktree path where branch is currently checked out
// in repo, or "" if no worktree checks it out.
func CheckedOut(repo, branch string) string {
	out, _ := Git(repo, "worktree", "list", "--porcelain")
	var dir string
	for line := range strings.SplitSeq(out, "\n") {
		if d, ok := strings.CutPrefix(line, "worktree "); ok {
			dir = d
		} else if line == "branch refs/heads/"+branch {
			return dir
		}
	}
	return ""
}

// Branch returns the current branch name of dir, or "" if detached or not a repo.
func Branch(dir string) string {
	b, err := Git(dir, "branch", "--show-current")
	if err != nil {
		return ""
	}
	return b
}

// DefaultBranch returns the repository's default branch ref (such as
// origin/main or main) for diffing a worktree against its base.
func DefaultBranch(dir string) string {
	if ref, err := Git(dir, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil && ref != "" {
		return ref
	}
	for _, candidate := range []string{"origin/main", "origin/master", "main", "master"} {
		if _, err := Git(dir, "rev-parse", "--verify", "--quiet", candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// LastCommit returns the commit timestamp and subject of HEAD in dir.
func LastCommit(dir string) (time.Time, string) {
	out, _ := Git(dir, "log", "-1", "--format=%cI%x00%s")
	at, subject, _ := strings.Cut(out, "\x00")
	t, _ := time.Parse(time.RFC3339, at)
	return t, subject
}

func resolveGitDir(dir string) string {
	gitDir := filepath.Join(dir, ".git")
	info, err := os.Stat(gitDir)
	if err != nil || info.IsDir() {
		return gitDir
	}
	data, err := os.ReadFile(gitDir) //nolint:gosec // reads .git file inside local git worktree
	if err != nil {
		return gitDir
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if !ok {
		return gitDir
	}
	if !filepath.IsAbs(target) {
		return filepath.Join(dir, target)
	}
	return target
}

// Activity returns when git last updated HEAD in dir (falling back to the
// directory's mtime when no git log exists).
func Activity(dir string) time.Time {
	gitDir := resolveGitDir(dir)
	if info, err := os.Stat(filepath.Join(gitDir, "logs", "HEAD")); err == nil { //nolint:gosec // stats local git HEAD reflog for mtime
		return info.ModTime()
	}
	if info, err := os.Stat(dir); err == nil {
		return info.ModTime()
	}
	return time.Time{}
}

// LabelFor computes a stable Rex place label for dir relative to home,
// normalizing symlink-resolved paths (such as /private/var on macOS).
func LabelFor(dir, home string) string {
	if realHome, err := filepath.EvalSymlinks(home); err == nil && realHome != home {
		if rel, err := filepath.Rel(realHome, dir); err == nil && !strings.HasPrefix(rel, "..") {
			dir = filepath.Join(home, rel)
		}
	}
	return rex.Label(dir, home)
}

// IsWorktree reports whether dir is a git checkout at root/PROJECT/NAME.
func IsWorktree(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(rel, "..") || strings.Count(rel, "/") != 1 {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// CopyIgnored copies git-ignored files (such as .env) from main into dir in
// pure Go without requiring rsync.
func CopyIgnored(main, dir string) error {
	files, err := ListIgnored(main)
	if err != nil {
		return err
	}
	return CopyRelPaths(main, dir, files)
}

// DeleteBranch deletes branch from main once merged. Because squash merges
// leave commits unreachable from the base branch, it falls back to checking
// whether GitHub marks the branch's pull request MERGED. With force, it
// deletes the branch unconditionally.
func DeleteBranch(main, branch string, force bool) error {
	if force {
		_, err := Git(main, "branch", "-D", branch)
		return err
	}
	if _, err := Git(main, "branch", "-d", branch); err == nil {
		return nil
	}
	if state, _ := RunIn(main, "gh", "pr", "view", branch, "--json", "state", "--jq", ".state"); state != "MERGED" {
		return fmt.Errorf("kept the branch %s: git doesn't call it merged, and GitHub shows no merged pull request for it", branch)
	}
	_, err := Git(main, "branch", "-D", branch)
	return err
}

// Resolve finds root/PROJECT/NAME from PROJECT/NAME or an unambiguous NAME,
// preferring from's project when multiple projects share NAME.
func Resolve(root, from, name string) (string, error) {
	if strings.Contains(name, "/") {
		dir := filepath.Join(root, name)
		_, err := os.Stat(filepath.Join(dir, ".git"))
		return dir, err
	}
	matches, _ := filepath.Glob(filepath.Join(root, "*", name, ".git"))
	if main, err := MainCheckout(from); err == nil {
		if mine := filepath.Join(root, filepath.Base(main), name, ".git"); slices.Contains(matches, mine) {
			matches = []string{mine}
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("no worktree named %s under %s", name, root)
	case 1:
		return filepath.Dir(matches[0]), nil
	}
	return "", fmt.Errorf("several projects have a worktree named %s, so name it as PROJECT/%s", name, name)
}

// Dirs lists every root/PROJECT/NAME checkout with basic folder metadata,
// ordered with current's project first and latest activity first.
func Dirs(root, current string) []Info {
	gits, _ := filepath.Glob(filepath.Join(root, "*", "*", ".git"))
	wts := make([]Info, len(gits))
	for i, g := range gits {
		dir := filepath.Dir(g)
		wts[i] = Info{Project: filepath.Base(filepath.Dir(dir)), Name: filepath.Base(dir), Path: dir, Updated: Activity(dir)}
	}
	Sort(wts, current)
	return wts
}

// Sort orders worktrees with current's project first, then by project name and
// most recent update first.
func Sort(wts []Info, current string) {
	slices.SortStableFunc(wts, func(a, b Info) int {
		if mine := a.Project == current; mine != (b.Project == current) {
			if mine {
				return -1
			}
			return 1
		}
		return cmp.Or(strings.Compare(a.Project, b.Project), b.Updated.Compare(a.Updated))
	})
}
