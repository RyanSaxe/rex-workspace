// Multi-host remote worktree provisioning, remote cache GC, cross-host agent
// discovery (`rws agents`), and cross-host messaging (`rws send`).
package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/RyanSaxe/rex-workspace/agents"
	"github.com/RyanSaxe/rex-workspace/layout"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
)

func normalizeHost(host string) string {
	if strings.EqualFold(strings.TrimSpace(host), "local") {
		return ""
	}
	return strings.TrimSpace(host)
}

// AgentInfo is one running coding agent returned by `rws agents --json`.
type AgentInfo struct {
	Host      string    `json:"host"`
	SessionID string    `json:"session_id"`
	BlockID   string    `json:"block_id"`
	Label     string    `json:"label"`
	Folder    string    `json:"folder"`
	App       string    `json:"app,omitempty"`
	Title     string    `json:"title,omitempty"`
	Status    string    `json:"status"`
	Updated   time.Time `json:"updated"`
}

type remoteNewOpts struct {
	host, from, name, base, syncMode string
	start                            startOpts
}

func (e Env) newRemoteWorktree(opts remoteNewOpts) error {
	if strings.ContainsAny(opts.name, "/ ") {
		return fmt.Errorf("%q contains a slash or space; worktree name must be a single segment", opts.name)
	}
	if !slices.Contains([]string{"none", "ignored", "dirty"}, opts.syncMode) {
		return fmt.Errorf("invalid --sync %q (want none, ignored, or dirty)", opts.syncMode)
	}
	c, err := e.loadConfig()
	if err != nil {
		return err
	}
	spec, err := e.validateStartOpts(c, opts.start)
	if err != nil {
		return err
	}
	main, err := worktree.MainCheckout(opts.from)
	if err != nil {
		return err
	}
	remote := rex.Rex{Host: opts.host}
	remoteHome, err := remote.Exec("", []string{"/bin/sh", "-c", `printf '%s' "$HOME"`})
	if err != nil {
		return fmt.Errorf("querying $HOME on host %s: %w", opts.host, err)
	}
	slug := worktree.RepoSlug(worktree.OriginURL(main), filepath.Base(main))
	cacheDir := filepath.Join(remoteHome, ".local", "share", "rws", "repos", slug)
	wtDir := filepath.Join(remoteHome, "worktrees", filepath.Base(slug), opts.name)

	if err := provisionRemoteWorktree(remote, opts, main, cacheDir, wtDir); err != nil {
		return err
	}
	return e.openRemotePlace(remotePlaceOpts{
		remote: remote, remoteHome: remoteHome, cacheDir: cacheDir, wtDir: wtDir,
		cfg: c, spec: spec, start: opts.start,
	})
}

func provisionRemoteWorktree(remote rex.Rex, opts remoteNewOpts, main, cacheDir, wtDir string) error {
	if err := ensureRemoteRepo(remote, main, cacheDir); err != nil {
		return err
	}
	if err := createRemoteWorktreeDir(remote, cacheDir, wtDir, opts.name, opts.base); err != nil {
		return err
	}
	if err := syncFilesToRemote(remote, main, wtDir, opts.syncMode); err != nil {
		_, _ = remote.Exec("", []string{"git", "-C", cacheDir, "worktree", "remove", "--force", wtDir})
		_, _ = remote.Exec("", []string{"git", "-C", cacheDir, "branch", "-D", opts.name})
		return err
	}
	return nil
}

func ensureRemoteRepo(remote rex.Rex, localMain, cacheDir string) error {
	check := `test -d "$1/.git"`
	if _, err := remote.Exec("", []string{"/bin/sh", "-c", check, "sh", cacheDir}); err == nil {
		if _, fetchErr := remote.Exec("", []string{"git", "-C", cacheDir, "fetch", "--all", "--prune"}); fetchErr == nil {
			return nil
		}
		return syncRemoteCacheViaBundle(remote, localMain, cacheDir, true)
	}
	origin := worktree.OriginURL(localMain)
	if origin != "" {
		script := `mkdir -p "$(dirname "$1")" && git clone "$2" "$1"`
		if _, err := remote.Exec("", []string{"/bin/sh", "-c", script, "sh", cacheDir, origin}); err == nil {
			return nil
		}
	}
	return syncRemoteCacheViaBundle(remote, localMain, cacheDir, false)
}

func syncRemoteCacheViaBundle(remote rex.Rex, localMain, cacheDir string, existing bool) error {
	tmpDir, err := os.MkdirTemp("", "rws-bundle-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	bundleName := "repo.bundle"
	bundlePath := filepath.Join(tmpDir, bundleName)
	if err := worktree.CreateBundle(localMain, "HEAD", bundlePath); err != nil {
		return fmt.Errorf("creating git bundle: %w", err)
	}
	remoteTmp, err := remote.Exec("", []string{"mktemp", "-d"})
	if err != nil {
		return fmt.Errorf("creating remote temp dir on %s: %w", remote.Host, err)
	}
	defer func() { _, _ = remote.Exec("", []string{"rm", "-rf", remoteTmp}) }()
	if err := remote.CopyFiles(tmpDir, remoteTmp, []string{bundleName}); err != nil {
		return fmt.Errorf("transferring git bundle to %s: %w", remote.Host, err)
	}
	script := `mkdir -p "$(dirname "$1")" && git clone "$2/repo.bundle" "$1"`
	if existing {
		script = `git -C "$1" fetch "$2/repo.bundle" HEAD && git -C "$1" checkout -f --detach FETCH_HEAD`
	}
	_, err = remote.Exec("", []string{"/bin/sh", "-c", script, "sh", cacheDir, remoteTmp})
	return err
}

func createRemoteWorktreeDir(remote rex.Rex, cacheDir, wtDir, name, base string) error {
	ref := cmp.Or(base, "HEAD")
	script := `mkdir -p "$(dirname "$2")" && git -C "$1" worktree add -b "$3" "$2" "$4"`
	_, err := remote.Exec("", []string{"/bin/sh", "-c", script, "sh", cacheDir, wtDir, name, ref})
	return err
}

func syncFilesToRemote(remote rex.Rex, localMain, remoteWT, mode string) error {
	if mode == "none" {
		return nil
	}
	var paths []string
	ignored, err := worktree.ListIgnored(localMain)
	if err != nil {
		return err
	}
	paths = append(paths, ignored...)
	if mode == "dirty" {
		dirty, err := worktree.ListDirty(localMain)
		if err != nil {
			return err
		}
		paths = append(paths, dirty...)
	}
	return remote.CopyFiles(localMain, remoteWT, paths)
}

type remotePlaceOpts struct {
	remote     rex.Rex
	remoteHome string
	cacheDir   string
	wtDir      string
	cfg        Config
	spec       agents.Spec
	start      startOpts
}

func (e Env) openRemotePlace(o remotePlaceOpts) error {
	snap, err := o.remote.Snapshot()
	if err != nil {
		return err
	}
	vars := map[string][]string{
		"{editor}": {e.editor(o.cfg)},
		"{pr}":     nil,
		"{file}":   nil,
		"{dir}":    {o.wtDir},
		"{name}":   {filepath.Base(o.wtDir)},
	}
	if o.spec.Command != "" {
		vars["{agent}"] = agents.CommandForSpec(o.spec, o.start.flags)
		vars["{prompt}"] = agents.PromptArgsForSpec(o.spec, o.start.prompt)
	}
	panes, err := layout.Load(e.LayoutsDir, cmp.Or(o.start.layout, o.cfg.Layout, "agent"), builtinLayouts, vars)
	if err != nil {
		return err
	}
	label := rex.Label(o.wtDir, o.remoteHome)
	if err := createRemotePlace(o, snap, label, panes); err != nil {
		return err
	}
	fmt.Printf("%s:%s\n", o.remote.Host, o.wtDir)
	return nil
}

func createRemotePlace(o remotePlaceOpts, snap rex.Snapshot, label string, panes []layout.Pane) error {
	if cmp.Or(o.start.openAs, o.cfg.OpenAs) != "tab" {
		_, err := o.remote.Create(label, o.wtDir, panes)
		return err
	}
	projectLabel := filepath.Base(o.cacheDir)
	session, ok := snap.Session(projectLabel)
	if !ok {
		project, err := o.remote.Create(projectLabel, o.cacheDir, []layout.Pane{{}})
		if err != nil {
			return err
		}
		session = project.Session
	}
	_, err := o.remote.CreateTab(session, label, o.wtDir, panes)
	return err
}

func (e Env) removeRemoteWorktree(host, name string, force bool) error {
	remote := rex.Rex{Host: host}
	remoteHome, err := remote.Exec("", []string{"/bin/sh", "-c", `printf '%s' "$HOME"`})
	if err != nil {
		return err
	}
	forceFlag := ""
	if force {
		forceFlag = "--force"
	}
	script := `set -eu
root="$1/worktrees"
name="$2"
if printf '%s' "$name" | grep -q '/'; then
  wt="$root/$name"
else
  matches=$(find "$root" -mindepth 2 -maxdepth 2 -name "$name" -type d 2>/dev/null)
  count=$(printf '%s\n' "$matches" | sed '/^$/d' | wc -l | tr -d ' ')
  [ "$count" -eq 1 ] || { echo "ambiguous or missing remote worktree $name" >&2; exit 1; }
  wt="$matches"
fi
common=$(git -C "$wt" rev-parse --path-format=absolute --git-common-dir)
main=$(dirname "$common")
branch=$(git -C "$wt" branch --show-current || true)
git -C "$main" worktree remove $3 "$wt"
if [ -n "$branch" ]; then
  if [ -n "$3" ]; then git -C "$main" branch -D "$branch"
  else git -C "$main" branch -d "$branch" || true
  fi
fi
printf '%s' "$wt"`
	wtPath, err := remote.Exec("", []string{"/bin/sh", "-c", script, "sh", remoteHome, name, forceFlag})
	if err != nil {
		return err
	}
	label := rex.Label(wtPath, remoteHome)
	if p, found, _ := rex.Find(remote, label); found {
		return remote.Kill(p)
	}
	return nil
}

func (e Env) runGC(host string) error {
	host = normalizeHost(host)
	if host == "" {
		return errors.New("pass a remote --host LABEL to prune cached remote clones")
	}
	remote := rex.Rex{Host: host}
	script := `set -eu
base="$HOME/.local/share/rws/repos"
[ -d "$base" ] || exit 0
for repo in "$base"/*/*; do
  [ -d "$repo/.git" ] || continue
  count=$(git -C "$repo" worktree list --porcelain | grep -c '^worktree ' || true)
  if [ "$count" -le 1 ]; then
    rm -rf "$repo"
    printf 'removed %s\n' "$repo"
  fi
done`
	out, err := remote.Exec("", []string{"/bin/sh", "-c", script})
	if out != "" {
		fmt.Println(out)
	}
	return err
}

const remoteListWorktreesScript = `root="$HOME/worktrees"
[ -d "$root" ] || exit 0
for dir in "$root"/*/*; do
  [ -e "$dir/.git" ] || continue
  proj=$(basename "$(dirname "$dir")")
  name=$(basename "$dir")
  branch=$(git -C "$dir" branch --show-current 2>/dev/null || true)
  dirty=0
  [ -n "$(git -C "$dir" status --porcelain 2>/dev/null)" ] && dirty=1
  meta=$(git -C "$dir" log -1 --format='%ct	%s' 2>/dev/null || printf '0\t')
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$proj" "$name" "$dir" "$branch" "$dirty" "$meta"
done`

func listRemoteWorktrees(host string, snap rex.Snapshot) ([]worktreeEntry, error) {
	out, err := (rex.Rex{Host: host}).Exec("", []string{"/bin/sh", "-c", remoteListWorktreesScript})
	if err != nil {
		return nil, err
	}
	statuses := snap.Statuses()
	var entries []worktreeEntry
	for line := range strings.SplitSeq(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if entry, ok := parseRemoteWorktreeLine(host, line, statuses); ok {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func parseRemoteWorktreeLine(host, line string, statuses map[string]rex.Status) (worktreeEntry, bool) {
	parts := strings.SplitN(line, "\t", 7)
	if len(parts) < 5 {
		return worktreeEntry{}, false
	}
	proj, name, dir, branch, dirtyStr := parts[0], parts[1], parts[2], parts[3], parts[4]
	var updated time.Time
	if len(parts) >= 6 {
		if ts, err := strconv.ParseInt(strings.TrimSpace(parts[5]), 10, 64); err == nil && ts > 0 {
			updated = time.Unix(ts, 0)
		}
	}
	subject := ""
	if len(parts) >= 7 {
		subject = parts[6]
	}
	state := ""
	if st, ok := statuses[proj+"/"+name]; ok {
		state = st.String()
	}
	return worktreeEntry{
		Host: host,
		Info: worktree.Info{
			Project: proj, Name: name, Path: dir, Branch: branch,
			Dirty: dirtyStr == "1", Updated: updated, Subject: subject, State: state,
		},
	}, true
}

func collectSnapshots(host string, all bool) ([]rex.Snapshot, error) {
	host = normalizeHost(host)
	if host != "" {
		s, err := (rex.Rex{Host: host}).Snapshot()
		if err != nil {
			return nil, err
		}
		return []rex.Snapshot{s}, nil
	}
	if !all {
		s, err := (rex.Rex{}).Snapshot()
		if err != nil {
			return nil, err
		}
		return []rex.Snapshot{s}, nil
	}
	hosts, _ := rex.Hosts()
	labels := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if h.Label != "" {
			labels = append(labels, h.Label)
		}
	}
	return rex.SnapshotAll(labels)
}

func (e Env) printAgents(host string, all, asJSON bool) error {
	snaps, err := collectSnapshots(host, all)
	if err != nil {
		return err
	}
	list := []AgentInfo{}
	for _, s := range snaps {
		h := cmp.Or(s.Host, "local")
		for _, p := range s.Agents() {
			list = append(list, AgentInfo{
				Host: h, SessionID: p.Session, BlockID: p.ID, Label: cmp.Or(p.TabName, p.Label),
				Folder: p.Folder, App: p.App, Title: p.Title, Status: p.Status.String(), Updated: p.Updated,
			})
		}
	}
	slices.SortFunc(list, func(a, b AgentInfo) int { return b.Updated.Compare(a.Updated) })
	if asJSON {
		out, err := json.MarshalIndent(list, "", "  ")
		fmt.Println(string(out))
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for _, a := range list {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", a.Host, a.Label, a.Status, a.BlockID, cmp.Or(a.Title, a.App))
	}
	return tw.Flush()
}

func (e Env) sendToAgent(target, text string, waitIdle bool, timeout time.Duration) error {
	host, hasHost, query := parseTarget(target)
	snaps, err := collectSnapshots(host, !hasHost)
	if err != nil {
		return err
	}
	pane, err := findTargetPane(snaps, target, query)
	if err != nil {
		return err
	}
	return (rex.Rex{Host: pane.Host}).Send(pane, text, waitIdle, timeout)
}

func parseTarget(target string) (host string, hasHost bool, query string) {
	if strings.HasPrefix(target, "block:") || strings.HasPrefix(target, "session:") {
		return "", false, target
	}
	if h, rest, ok := strings.Cut(target, ":"); ok && h != "" && rest != "" {
		return normalizeHost(h), true, rest
	}
	return "", false, target
}

func paneMatchesQuery(p rex.Pane, query string) (exact, labelMatch bool) {
	if p.ID == query {
		return true, false
	}
	if sess, blk, ok := strings.Cut(query, "/"); ok && strings.HasPrefix(blk, "block:") {
		return p.Session == sess && p.ID == blk, false
	}
	if p.Status != rex.Open && (p.Label == query || p.TabName == query) {
		return false, true
	}
	return false, false
}

func findTargetPane(snaps []rex.Snapshot, target, query string) (rex.Pane, error) {
	var matches []rex.Pane
	for _, s := range snaps {
		for _, p := range s.Panes {
			exact, labelMatch := paneMatchesQuery(p, query)
			if exact {
				return p, nil
			}
			if labelMatch {
				matches = append(matches, p)
			}
		}
	}
	switch len(matches) {
	case 0:
		return rex.Pane{}, fmt.Errorf("no active agent matching %q", target)
	case 1:
		return matches[0], nil
	default:
		choices := make([]string, len(matches))
		for i, m := range matches {
			choices[i] = fmt.Sprintf("%s:%s (%s)", cmp.Or(m.Host, "local"), cmp.Or(m.TabName, m.Label), m.ID)
		}
		return rex.Pane{}, fmt.Errorf("multiple agents match %q; pass exact block_id (%s)", target, strings.Join(choices, ", "))
	}
}
