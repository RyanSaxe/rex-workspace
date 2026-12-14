// Worktrees picker tab: progressive worktree loading, dirty/PR status, inline
// merge-base diff pager, Ctrl-T new worktree prompt, Ctrl-O PR browser open,
// and Ctrl-X removal with uncommitted-changes confirmation.
package pickers

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/junegunn/go-shellwords"
)

type worktreeRow struct {
	worktree.Info
	base string
	pr   string
}

// Worktrees returns a single-tab popup listing git worktrees progressively,
// with colored git previews, Enter to open, Ctrl-T new worktree, Ctrl-X remove
// (confirming if dirty), Ctrl-F files, Ctrl-G inline merge-base diff, and
// Ctrl-O open GitHub PR in browser.
func Worktrees(b rex.Backend, opts Options) popup.Popup {
	return popup.Popup{
		Noun: "worktrees",
		Tabs: []popup.Tab{{Name: "Worktrees", Empty: "No worktrees under " + tilde(opts.home(), opts.worktreeRoot()) + "."}},
		Load: func(_ int, show func([]popup.Row)) ([]popup.Row, error) {
			return loadWorktreeTab(b, opts, show)
		},
		Fetch: func(r popup.Row) (any, error) {
			w, ok := r.Data.(worktreeRow)
			if !ok {
				return "", nil
			}
			return gitSummary(w.Path), nil
		},
		Actions: worktreeActions(b, opts),
	}
}

func loadWorktreeTab(b rex.Backend, opts Options, show func([]popup.Row)) ([]popup.Row, error) {
	home := opts.home()
	dirs := worktree.Dirs(opts.worktreeRoot(), currentProjectName())
	prsCh := make(chan map[string]map[string]string, 1)
	go func() { prsCh <- openPullRequests(dirs) }()

	if show != nil && len(dirs) > 0 {
		early := make([]popup.Row, len(dirs))
		for i, w := range dirs {
			early[i] = popup.Row{ID: "wt:" + w.Path, Title: w.Name, Detail: tilde(home, w.Path), Data: worktreeRow{Info: w}}
		}
		show(early)
	}
	wts, err := listWorktrees(b, opts)
	if err != nil {
		return nil, err
	}
	bases := perProject(wts, worktree.DefaultBranch)
	rows := formatWorktreeRows(wts, bases)
	if show != nil {
		show(slices.Clone(rows))
	}
	openPRs := <-prsCh
	for i := range rows {
		w := rows[i].Data.(worktreeRow)
		w.pr = openPRs[w.Project][w.Branch]
		rows[i].Data = w
	}
	return rows, nil
}

func formatWorktreeRows(wts []worktree.Info, bases map[string]string) []popup.Row {
	rows := make([]popup.Row, len(wts))
	for i, w := range wts {
		parts := []string{w.Project}
		if w.Branch != "" && w.Branch != w.Name {
			parts = append(parts, w.Branch)
		}
		if w.Dirty {
			parts = append(parts, "modified")
		}
		if w.Subject != "" {
			parts = append(parts, w.Subject)
		}
		rows[i] = popup.Row{
			ID:        "wt:" + w.Path,
			Title:     w.Name,
			Detail:    strings.Join(parts, " · "),
			Qualifier: relAge(w.Updated),
			Data:      worktreeRow{Info: w, base: bases[w.Project]},
		}
		if s, ok := rex.ParseStatus(w.State); ok {
			rows[i].Tag = statusTag(s)
		}
	}
	return rows
}

func listWorktrees(b rex.Backend, opts Options) ([]worktree.Info, error) {
	snapFn := func() (rex.Snapshot, error) { return loadSnapshot(b, opts, TabWorktrees) }
	if opts.ListWorktrees != nil {
		return opts.ListWorktrees(snapFn)
	}
	home, current := opts.home(), currentProjectName()
	wts := worktree.Dirs(opts.worktreeRoot(), current)
	snap, _ := snapFn()
	states := snap.Statuses()
	for i := range wts {
		if s, ok := states[worktree.LabelFor(wts[i].Path, home)]; ok {
			wts[i].State = s.String()
		}
		fillWorktreeGit(&wts[i])
	}
	worktree.Sort(wts, current)
	return wts, nil
}

func fillWorktreeGit(w *worktree.Info) {
	status, _ := worktree.Git(w.Path, "status", "--porcelain=v2", "--branch")
	for line := range strings.SplitSeq(status, "\n") {
		if b, ok := strings.CutPrefix(line, "# branch.head "); ok {
			w.Branch = b
		} else if line != "" && line[0] != '#' {
			w.Dirty = true
		}
	}
	w.Updated, w.Subject = worktree.LastCommit(w.Path)
}

func worktreeActions(b rex.Backend, opts Options) []popup.Action {
	actions := []popup.Action{
		{Key: "enter", Help: "go", Run: func(r popup.Row) tea.Cmd {
			w := r.Data.(worktreeRow)
			return popup.Do(func() error { return openDir(b, opts, w.Path) }, popup.Quit)
		}},
	}
	if opts.CreateWorktree != nil {
		actions = append(actions, popup.Action{
			Key: "ctrl+t", Help: "new", Always: true,
			Run: func(r popup.Row) tea.Cmd { return askNewWorktree(opts, r) },
		})
	}
	actions = append(actions,
		popup.Action{Key: "ctrl+x", Help: "remove", Run: func(r popup.Row) tea.Cmd {
			return removeWorktreeCmd(b, opts, r.Data.(worktreeRow))
		}},
		filesDrillAction(b, opts, func(r popup.Row) string { return r.Data.(worktreeRow).Path }),
		popup.Action{
			Key: "ctrl+g", Help: "diff",
			When: func(_ int, r popup.Row) bool { return r.Data.(worktreeRow).base != "" },
			Run:  func(r popup.Row) tea.Cmd { return diffPagerCmd(r.Data.(worktreeRow)) },
		},
		popup.Action{
			Key: "ctrl+o", Help: "browser",
			When: func(_ int, r popup.Row) bool { return r.Data.(worktreeRow).pr != "" },
			Run: func(r popup.Row) tea.Cmd {
				url := r.Data.(worktreeRow).pr
				return popup.Do(func() error {
					_, err := worktree.RunIn("", "gh", "pr", "view", url, "--web")
					return err
				}, popup.Notice("opened "+url))
			},
		},
	)
	return actions
}

func diffPagerCmd(w worktreeRow) tea.Cmd {
	pager := exec.Command("git", "-C", w.Path, "--paginate", "diff", "--merge-base", w.base) //nolint:gosec // runs git diff through the user's configured git pager
	// Drop -F (--quit-if-one-screen) from git's default LESS=FRX so short diffs
	// stay open in the user's pager until they quit back to the popup.
	pager.Env = setEnv(os.Environ(), "LESS", "RX")
	return tea.ExecProcess(pager, func(err error) tea.Msg {
		if err != nil {
			return popup.Notice(err.Error())
		}
		return popup.Notice("")
	})
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return append(out, prefix+value)
}

func askNewWorktree(opts Options, r popup.Row) tea.Cmd {
	from := "."
	if w, ok := r.Data.(worktreeRow); ok && currentProjectName() == "" {
		from = w.Path
	}
	mainRepo, err := worktree.MainCheckout(from)
	if err != nil {
		return popup.Say(err.Error())
	}
	agentHint := opts.DefaultAgent
	if agentHint == "" {
		agentHint = "default"
	}
	return popup.Ask("name of the new worktree of "+filepath.Base(mainRepo)+":", func(name string) tea.Cmd {
		if strings.TrimSpace(name) == "" {
			return nil
		}
		return popup.Ask("agent and flags (empty for "+agentHint+"):", func(answer string) tea.Cmd {
			return popup.Ask("prompt:", func(prompt string) tea.Cmd {
				return tea.Batch(popup.Say("making "+name+"…"), popup.Do(func() error {
					agent, flags, parseErr := parseAgentAnswer(answer)
					if parseErr != nil {
						return parseErr
					}
					return opts.CreateWorktree(NewWorktreeRequest{
						From: mainRepo, Name: name, Agent: agent, Flags: flags, Prompt: prompt,
					})
				}, popup.Quit))
			})
		})
	})
}

func parseAgentAnswer(answer string) (agent string, flags []string, err error) {
	parser := shellwords.NewParser()
	words, err := parser.Parse(answer)
	if err == nil && parser.Position >= 0 {
		err = fmt.Errorf("put %q in quotes, or the agent never gets it", answer[parser.Position:])
	}
	if len(words) > 0 && !strings.HasPrefix(words[0], "-") {
		return words[0], words[1:], err
	}
	return "", words, err
}

func removeWorktreeCmd(b rex.Backend, opts Options, w worktreeRow) tea.Cmd {
	name := w.Project + "/" + w.Name
	rm := func(force bool) tea.Cmd {
		return func() tea.Msg {
			var err error
			if opts.RemoveWorktree != nil {
				err = opts.RemoveWorktree(w.Info, force)
			} else {
				err = defaultRemoveWorktree(b, opts.home(), w.Info, force)
			}
			if err != nil {
				return popup.Reload(err.Error())
			}
			return popup.Reload("removed " + name)
		}
	}
	ask := popup.Ask(w.Name+" has uncommitted changes. Remove it and its branch anyway? (y/N)", func(answer string) tea.Cmd {
		if strings.EqualFold(answer, "y") {
			return rm(true)
		}
		return nil
	})
	return func() tea.Msg {
		if changes, _ := worktree.Git(w.Path, "status", "--porcelain"); changes == "" {
			return rm(false)()
		}
		return ask()
	}
}

func defaultRemoveWorktree(b rex.Backend, home string, wt worktree.Info, force bool) error {
	mainRepo, err := worktree.MainCheckout(wt.Path)
	if err != nil {
		return err
	}
	branch, _ := worktree.Git(wt.Path, "branch", "--show-current")
	args := []string{"worktree", "remove", wt.Path}
	if force {
		args = append(args, "--force")
	}
	if _, err := worktree.Git(mainRepo, args...); err != nil {
		return err
	}
	var branchErr error
	if branch != "" {
		branchErr = worktree.DeleteBranch(mainRepo, branch, force)
	}
	if place, found, err := rex.Find(b, worktree.LabelFor(wt.Path, home)); err == nil && found {
		if err := b.Kill(place); err != nil {
			return err
		}
	}
	return branchErr
}

func currentProjectName() string {
	mainRepo, err := worktree.MainCheckout(".")
	if err != nil {
		return ""
	}
	return filepath.Base(mainRepo)
}

func perProject[T any](wts []worktree.Info, work func(dir string) T) map[string]T {
	var mu sync.Mutex
	var wg sync.WaitGroup
	results, started := map[string]T{}, map[string]bool{}
	for _, w := range wts {
		if started[w.Project] {
			continue
		}
		started[w.Project] = true
		wg.Go(func() {
			res := work(w.Path)
			mu.Lock()
			results[w.Project] = res
			mu.Unlock()
		})
	}
	wg.Wait()
	return results
}

var githubRemoteRe = regexp.MustCompile(`github\.com[:/]([^/]+)/([^/]+?)(?:\.git)?/?$`)

func openPullRequests(wts []worktree.Info) map[string]map[string]string {
	if _, err := exec.LookPath("gh"); err != nil {
		return nil
	}
	remotes := perProject(wts, func(dir string) []string {
		url, _ := worktree.Git(dir, "remote", "get-url", "origin")
		if m := githubRemoteRe.FindStringSubmatch(url); m != nil {
			return m[1:]
		}
		return nil
	})
	projects := slices.DeleteFunc(slices.Sorted(maps.Keys(remotes)), func(p string) bool { return remotes[p] == nil })
	if len(projects) == 0 {
		return nil
	}
	var query strings.Builder
	for i, p := range projects {
		fmt.Fprintf(&query, "p%d: repository(owner: %q, name: %q) { pullRequests(states: OPEN, first: 100, orderBy: {field: UPDATED_AT, direction: DESC}) { nodes { headRefName url isCrossRepository } } }\n", i, remotes[p][0], remotes[p][1])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "gh", "api", "graphql", "-f", "query={"+query.String()+"}").Output() //nolint:gosec // queries GitHub via local gh CLI
	return parsePRGraphQL(projects, out)
}

func parsePRGraphQL(projects []string, raw []byte) map[string]map[string]string {
	var res struct {
		Data map[string]*struct {
			PullRequests struct {
				Nodes []struct {
					HeadRefName, URL  string
					IsCrossRepository bool
				}
			}
		}
	}
	_ = json.Unmarshal(raw, &res)
	found := map[string]map[string]string{}
	for i, p := range projects {
		repo := res.Data["p"+strconv.Itoa(i)]
		if repo == nil {
			continue
		}
		found[p] = map[string]string{}
		for _, pr := range repo.PullRequests.Nodes {
			if _, seen := found[p][pr.HeadRefName]; !seen && !pr.IsCrossRepository {
				found[p][pr.HeadRefName] = pr.URL
			}
		}
	}
	return found
}
