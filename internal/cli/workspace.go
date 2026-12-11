package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/RyanSaxe/rex-workspace/agents"
	"github.com/RyanSaxe/rex-workspace/layout"
	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
)

type startOpts struct {
	layout, agent, prompt, pr, file string
	flags                           []string
	openAs                          string
	show                            bool
}

func (e Env) resolveAgent(c Config, override string) (string, error) {
	a := cmp.Or(override, c.Agent)
	if a == "" {
		return "", fmt.Errorf("no agent configured: pass --agent or set agent in %s/config.toml", e.ConfigDir)
	}
	if !agents.IsKnown(a) {
		return "", fmt.Errorf("%q is not a supported agent (%s)", a, agents.Names())
	}
	return a, nil
}

func (e Env) openPlace(b rex.Backend, dir string, s startOpts, needsPlace bool) error {
	snap, err := b.Snapshot()
	if err != nil {
		return err
	}
	place, found, err := e.findOrCreatePlace(b, snap, dir, s, needsPlace)
	if err != nil {
		return err
	}
	if !found || (!e.Interactive && !s.show) {
		fmt.Println(dir)
		return nil
	}
	return b.Show(place)
}

func (e Env) findOrCreatePlace(b rex.Backend, snap rex.Snapshot, dir string, s startOpts, needsPlace bool) (rex.Place, bool, error) {
	if place, found := snap.Find(worktree.LabelFor(dir, e.Home)); found {
		return place, true, nil
	}
	if !b.Inside() {
		if needsPlace {
			return rex.Place{}, false, errors.New("no Rex terminal detected: run inside Rex")
		}
		return rex.Place{}, false, nil
	}
	place, err := e.createPlace(b, snap, dir, s)
	return place, err == nil, err
}

func (e Env) createPlace(b rex.Backend, snap rex.Snapshot, dir string, s startOpts) (rex.Place, error) {
	c, err := e.loadConfig()
	if err != nil {
		return rex.Place{}, err
	}
	word := func(v string) []string {
		if v == "" {
			return nil
		}
		return []string{v}
	}
	layoutName := cmp.Or(s.layout, "agent")
	vars := map[string][]string{
		"{pr}":   word(s.pr),
		"{file}": word(s.file),
		"{dir}":  {dir},
		"{name}": {filepath.Base(dir)},
	}
	if layoutName == "agent" || s.agent != "" || s.prompt != "" {
		a, err := e.resolveAgent(c, s.agent)
		if err != nil {
			return rex.Place{}, err
		}
		vars["{agent}"] = append([]string{a}, s.flags...)
		vars["{prompt}"] = agents.PromptArgs(a, s.prompt)
	}
	panes, err := layout.Load(e.LayoutsDir, layoutName, builtinLayouts, vars)
	if err != nil {
		return rex.Place{}, err
	}
	return e.makePlace(b, snap, dir, cmp.Or(s.openAs, c.OpenAs), panes)
}

func (e Env) makePlace(b rex.Backend, snap rex.Snapshot, dir, openAs string, panes []layout.Pane) (rex.Place, error) {
	c, _ := e.loadConfig()
	label := worktree.LabelFor(dir, e.Home)
	if openAs == "tab" && worktree.IsWorktree(e.worktreeRoot(c), dir) {
		return e.makeWorktreeTab(b, snap, dir, label, panes)
	}
	if session, ok := snap.Session(label); ok {
		return b.CreateTab(session, "", dir, panes)
	}
	return b.Create(label, dir, panes)
}

func (e Env) makeWorktreeTab(b rex.Backend, snap rex.Snapshot, dir, label string, panes []layout.Pane) (rex.Place, error) {
	main, err := worktree.MainCheckout(dir)
	if err != nil {
		return rex.Place{}, err
	}
	mainLabel := worktree.LabelFor(main, e.Home)
	session, ok := snap.Session(mainLabel)
	if !ok {
		project, err := b.Create(mainLabel, main, []layout.Pane{{}})
		if err != nil {
			return rex.Place{}, err
		}
		session = project.Session
	}
	return b.CreateTab(session, label, dir, panes)
}

func (e Env) runInTab(b rex.Backend, dir string, command []string) error {
	if !b.Inside() {
		return errors.New("no Rex terminal detected: run inside Rex")
	}
	snap, err := b.Snapshot()
	if err != nil {
		return err
	}
	place, found := snap.Find(worktree.LabelFor(dir, e.Home))
	if found {
		place, err = b.Tab(place, dir, command...)
	} else {
		c, cfgErr := e.loadConfig()
		if cfgErr != nil {
			return cfgErr
		}
		place, err = e.makePlace(b, snap, dir, c.OpenAs, []layout.Pane{{Run: layout.Line(command), Focus: true}})
	}
	if err != nil || !e.Interactive {
		return err
	}
	return b.Show(place)
}

func (e Env) newWorktree(b rex.Backend, from, name, base string, s startOpts) error {
	if strings.ContainsAny(name, "/ ") {
		return fmt.Errorf("%q contains a slash or space; worktree name must be a single segment", name)
	}
	c, err := e.loadConfig()
	if err != nil {
		return err
	}
	if _, err := e.resolveAgent(c, s.agent); err != nil {
		return err
	}
	if _, err := layout.Load(e.LayoutsDir, cmp.Or(s.layout, "agent"), builtinLayouts, nil); err != nil {
		return err
	}
	main, err := worktree.MainCheckout(from)
	if err != nil {
		return err
	}
	dir := filepath.Join(e.worktreeRoot(c), filepath.Base(main), name)
	label := worktree.LabelFor(dir, e.Home)
	if _, found, err := rex.Find(b, label); err != nil {
		return err
	} else if found {
		return fmt.Errorf("a Rex session or tab named %s is already open", label)
	}
	if _, err := worktree.Git(from, "worktree", "add", "-b", name, dir, cmp.Or(base, "HEAD")); err != nil {
		return err
	}
	if err := worktree.CopyIgnored(main, dir); err != nil {
		_, _ = worktree.Git(main, "worktree", "remove", "--force", dir)
		_, _ = worktree.Git(main, "branch", "-D", name)
		return err
	}
	return e.openPlace(b, dir, s, false)
}

func (e Env) pullRequest(b rex.Backend, from, number string, s startOpts) error {
	c, err := e.loadConfig()
	if err != nil {
		return err
	}
	main, err := worktree.MainCheckout(from)
	if err != nil {
		return err
	}
	view, err := worktree.RunIn(main, "gh", "pr", "view", number, "--json", "headRefName,url", "--jq", `.headRefName + " " + .url`)
	if err != nil {
		return err
	}
	branch, url, _ := strings.Cut(view, " ")
	s.pr = strings.Replace(strings.TrimPrefix(url, "https://github.com/"), "/pull/", "/pr/", 1)
	if dir := worktree.CheckedOut(main, branch); dir != "" {
		return e.openPlace(b, dir, s, false)
	}
	dir := filepath.Join(e.worktreeRoot(c), filepath.Base(main), "pr-"+number)
	if _, err := worktree.Git(main, "worktree", "add", "--detach", dir); err != nil {
		return err
	}
	if _, err := worktree.RunIn(dir, "gh", "pr", "checkout", number); err != nil {
		_, _ = worktree.Git(main, "worktree", "remove", "--force", dir)
		return err
	}
	if err := worktree.CopyIgnored(main, dir); err != nil {
		_, _ = worktree.Git(main, "worktree", "remove", "--force", dir)
		return err
	}
	return e.openPlace(b, dir, s, false)
}

func (e Env) removeWorktree(b rex.Backend, name string, force bool) error {
	c, err := e.loadConfig()
	if err != nil {
		return err
	}
	dir, err := worktree.Resolve(e.worktreeRoot(c), ".", name)
	if err != nil {
		return err
	}
	main, err := worktree.MainCheckout(dir)
	if err != nil {
		return err
	}
	branch, _ := worktree.Git(dir, "branch", "--show-current")
	args := []string{"worktree", "remove", dir}
	if force {
		args = append(args, "--force")
	}
	if _, err := worktree.Git(main, args...); err != nil {
		return err
	}
	var branchErr error
	if branch != "" {
		branchErr = worktree.DeleteBranch(main, branch, force)
	}
	if p, found, _ := rex.Find(b, worktree.LabelFor(dir, e.Home)); found {
		if err := b.Kill(p); err != nil {
			return err
		}
	}
	return branchErr
}

func (e Env) listWorktrees(snapshot func() (rex.Snapshot, error)) []worktree.Info {
	c, _ := e.loadConfig()
	current := currentProject()
	wts := worktree.Dirs(e.worktreeRoot(c), current)
	var states map[string]rex.Status
	var wg sync.WaitGroup
	wg.Go(func() {
		s, _ := snapshot()
		states = s.Statuses()
	})
	slots := make(chan struct{}, runtime.NumCPU())
	for i := range wts {
		w := &wts[i]
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			fillGitStatus(w)
		})
	}
	wg.Wait()
	for i, w := range wts {
		if s, ok := states[worktree.LabelFor(w.Path, e.Home)]; ok {
			wts[i].State = s.String()
		}
	}
	worktree.Sort(wts, current)
	return wts
}

func fillGitStatus(w *worktree.Info) {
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

func (e Env) printWorktrees(b rex.Backend, asJSON bool) error {
	wts := e.listWorktrees(b.Snapshot)
	if asJSON {
		out, err := json.MarshalIndent(wts, "", "  ")
		fmt.Println(string(out))
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for i, w := range wts {
		if i == 0 || w.Project != wts[i-1].Project {
			_, _ = fmt.Fprintln(tw, w.Project)
		}
		_, _ = fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", w.Name, w.Branch, map[bool]string{true: "modified"}[w.Dirty], w.State)
	}
	return tw.Flush()
}

func (e Env) printAgent() error {
	c, err := e.loadConfig()
	if err != nil {
		return err
	}
	agent, err := e.resolveAgent(c, "")
	if err != nil {
		return err
	}
	model, effort, err := agents.Settings(e.Home, agent)
	if err != nil {
		return err
	}
	for _, line := range [][2]string{{"agent", agent}, {"model", model}, {"effort", effort}} {
		fmt.Printf("%-8s%s\n", line[0], cmp.Or(line[1], "not set"))
	}
	return nil
}

func currentProject() string {
	main, err := worktree.MainCheckout(".")
	if err != nil {
		return ""
	}
	return filepath.Base(main)
}
