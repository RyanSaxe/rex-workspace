// Local workspace lifecycle: opening places, creating/listing/removing
// worktrees, checking out pull requests, and inspecting configured agents.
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

func needsAgent(s startOpts) bool {
	return cmp.Or(s.layout, "agent") == "agent" || s.agent != "" || s.prompt != ""
}

func trustWorktreeDir(home, dir string) error {
	realDir := dir
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		realDir = resolved
	}
	return agents.TrustFolder(home, realDir)
}

func (e Env) resolveAgentSpec(c Config, override string) (agents.Spec, error) {
	name := cmp.Or(override, c.Agent)
	if name == "" {
		return agents.Spec{}, fmt.Errorf("no agent configured: pass --agent or set agent in %s/config.toml", e.ConfigDir)
	}
	spec, ok := agents.ResolveSpec(name, c.Agents)
	if !ok {
		return agents.Spec{}, fmt.Errorf("%q is not a configured agent (available: %s)", name, strings.Join(agents.AvailableNames(c.Agents), ", "))
	}
	return spec, nil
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
	if err := b.Show(place); err != nil {
		if !needsPlace && rex.IsNoClientError(err) {
			fmt.Println(dir)
			return nil
		}
		return err
	}
	return nil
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
		"{editor}": {e.editor(c)},
		"{pr}":     word(s.pr),
		"{file}":   word(s.file),
		"{dir}":    {dir},
		"{name}":   {filepath.Base(dir)},
	}
	if needsAgent(s) {
		spec, specErr := e.resolveAgentSpec(c, s.agent)
		if specErr != nil {
			return rex.Place{}, specErr
		}
		vars["{agent}"] = agents.CommandForSpec(spec, s.flags)
		vars["{prompt}"] = agents.PromptArgsForSpec(spec, s.prompt)
	}
	panes, err := layout.Load(e.LayoutsDir, layoutName, builtinLayouts, vars)
	if err != nil {
		return rex.Place{}, err
	}
	return e.makePlace(b, snap, dir, cmp.Or(s.openAs, c.OpenAs), panes)
}

func (e Env) makePlace(b rex.Backend, snap rex.Snapshot, dir, openAs string, panes []layout.Pane) (rex.Place, error) {
	c, err := e.loadConfig()
	if err != nil {
		return rex.Place{}, err
	}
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
	if showErr := b.Show(place); showErr != nil && !rex.IsNoClientError(showErr) {
		return showErr
	}
	return nil
}

func (e Env) openFile(b rex.Backend, cfg Config, dir, path string) error {
	if !b.Inside() {
		return errors.New("no Rex terminal detected: run inside Rex")
	}
	vars := map[string][]string{
		"{editor}": {e.editor(cfg)},
		"{file}":   {path},
		"{dir}":    {dir},
		"{name}":   {filepath.Base(dir)},
	}
	panes, err := layout.Load(e.LayoutsDir, "file", builtinLayouts, vars)
	if err != nil {
		return err
	}
	snap, err := b.Snapshot()
	if err != nil {
		return err
	}
	place, found := snap.Find(worktree.LabelFor(dir, e.Home))
	if found {
		tabName := ""
		if place.Named {
			tabName = place.Label
		}
		place, err = b.CreateTab(place.Session, tabName, dir, panes)
	} else {
		place, err = e.makePlace(b, snap, dir, cfg.OpenAs, panes)
	}
	if err != nil || !e.Interactive {
		return err
	}
	if showErr := b.Show(place); showErr != nil && !rex.IsNoClientError(showErr) {
		return showErr
	}
	return nil
}

func (e Env) validateStartOpts(c Config, s startOpts) (agents.Spec, error) {
	var spec agents.Spec
	if needsAgent(s) {
		var err error
		if spec, err = e.resolveAgentSpec(c, s.agent); err != nil {
			return agents.Spec{}, err
		}
	}
	if _, err := layout.Load(e.LayoutsDir, cmp.Or(s.layout, "agent"), builtinLayouts, nil); err != nil {
		return agents.Spec{}, err
	}
	return spec, nil
}

func (e Env) newWorktree(b rex.Backend, from, name, base string, s startOpts) error {
	if strings.ContainsAny(name, "/ ") {
		return fmt.Errorf("%q contains a slash or space; worktree name must be a single segment", name)
	}
	c, err := e.loadConfig()
	if err != nil {
		return err
	}
	if _, err := e.validateStartOpts(c, s); err != nil {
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
	if err := e.createAndPrepareWorktree(from, main, dir, name, base); err != nil {
		return err
	}
	return e.openPlace(b, dir, s, false)
}

func (e Env) createAndPrepareWorktree(from, main, dir, name, base string) error {
	if _, err := worktree.Git(from, "worktree", "add", "-b", name, dir, cmp.Or(base, "HEAD")); err != nil {
		return err
	}
	if err := worktree.CopyIgnored(main, dir); err != nil {
		_, _ = worktree.Git(main, "worktree", "remove", "--force", dir)
		_, _ = worktree.Git(main, "branch", "-D", name)
		return err
	}
	return trustWorktreeDir(e.Home, dir)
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
	if err := trustWorktreeDir(e.Home, dir); err != nil {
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

func (e Env) listWorktrees(snapshot func() (rex.Snapshot, error)) ([]worktree.Info, error) {
	c, err := e.loadConfig()
	if err != nil {
		return nil, err
	}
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
	return wts, nil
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

type worktreeEntry struct {
	Host string `json:"host"`
	worktree.Info
}

func (e Env) printWorktrees(b rex.Backend, host string, all, asJSON bool) error {
	host = normalizeHost(host)
	entries := []worktreeEntry{}
	if host == "" {
		wts, err := e.listWorktrees(b.Snapshot)
		if err != nil {
			return err
		}
		for _, w := range wts {
			entries = append(entries, worktreeEntry{Host: "local", Info: w})
		}
	}
	if host != "" || all {
		remote, err := e.remoteWorktreeEntries(host)
		if err != nil {
			return err
		}
		entries = append(entries, remote...)
	}
	if asJSON {
		out, err := json.MarshalIndent(entries, "", "  ")
		fmt.Println(string(out))
		return err
	}
	return writeWorktreeTable(entries, host != "" || all)
}

func (e Env) remoteWorktreeEntries(host string) ([]worktreeEntry, error) {
	snaps, err := collectSnapshots(host, host == "")
	if err != nil {
		if host != "" {
			return nil, err
		}
		return nil, nil
	}
	var entries []worktreeEntry
	for _, s := range snaps {
		if s.Host == "" {
			continue
		}
		hostEntries, hostErr := listRemoteWorktrees(s.Host, s)
		if hostErr != nil {
			if host != "" {
				return nil, hostErr
			}
			continue
		}
		entries = append(entries, hostEntries...)
	}
	return entries, nil
}

func writeWorktreeTable(entries []worktreeEntry, showHost bool) error {
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for i, w := range entries {
		header := w.Project
		if showHost {
			header = w.Host + ":" + w.Project
		}
		prev := ""
		if i > 0 {
			prev = entries[i-1].Project
			if showHost {
				prev = entries[i-1].Host + ":" + entries[i-1].Project
			}
		}
		if i == 0 || header != prev {
			_, _ = fmt.Fprintln(tw, header)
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
	spec, err := e.resolveAgentSpec(c, "")
	if err != nil {
		return err
	}
	kind := cmp.Or(spec.SettingsKind, spec.Command)
	model, effort, err := agents.Settings(e.Home, kind)
	if err != nil {
		return err
	}
	for _, line := range [][2]string{{"agent", spec.Command}, {"model", model}, {"effort", effort}} {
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
