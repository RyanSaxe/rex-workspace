// CLI command routing and flag parsing for rws.
package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/RyanSaxe/rex-workspace/rex"
	"github.com/RyanSaxe/rex-workspace/worktree"
	"github.com/mattn/go-isatty"
)

// Main executes rws with argv (excluding argv[0]).
func Main(args []string) error {
	for _, v := range worktree.GitHookEnv {
		_ = os.Unsetenv(v)
	}
	env := defaultEnv()
	env.Interactive = isatty.IsTerminal(os.Stdout.Fd())
	backend := func(client string) rex.Backend { return rex.Detect(os.Getenv, client) }
	return Run(env, args, backend)
}

// Run executes an rws command using the supplied Env and backend factory.
func Run(env Env, args []string, backend func(client string) rex.Backend) error {
	if len(args) == 0 || slices.Contains([]string{"-h", "--help", "help"}, args[0]) {
		fmt.Print(usageText)
		return nil
	}
	cmd, rest := args[0], args[1:]
	if slices.Contains(rest, "-h") || slices.Contains(rest, "--help") {
		fmt.Print(usageText)
		return nil
	}
	return dispatch(env, cmd, rest, backend)
}

type parsedFlags struct {
	pos   []string
	vals  map[string]string
	bools map[string]bool
	extra []string
}

func parseFlags(args []string, valueFlags, boolFlags []string) (parsedFlags, error) {
	out := parsedFlags{vals: map[string]string{}, bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			out.extra = args[i+1:]
			break
		}
		if !strings.HasPrefix(a, "--") {
			out.pos = append(out.pos, a)
			continue
		}
		name, inline, hasInline := strings.Cut(a[2:], "=")
		switch {
		case slices.Contains(boolFlags, name):
			out.bools[name] = true
		case slices.Contains(valueFlags, name):
			if hasInline {
				out.vals[name] = inline
			} else if i+1 < len(args) {
				i++
				out.vals[name] = args[i]
			} else {
				return out, fmt.Errorf("--%s requires a value", name)
			}
		default:
			return out, fmt.Errorf("unknown flag --%s", name)
		}
	}
	return out, nil
}

func openAsFlag(p parsedFlags) (string, error) {
	if p.bools["tab"] && p.bools["session"] {
		return "", errors.New("pass either --tab or --session, not both")
	}
	if p.bools["tab"] {
		return "tab", nil
	}
	if p.bools["session"] {
		return "session", nil
	}
	return "", nil
}

type cmdHandler func(Env, []string, func(string) rex.Backend) error

var commandHandlers = map[string]cmdHandler{
	"open":   runOpen,
	"tab":    runTab,
	"new":    runNew,
	"pr":     runPR,
	"ls":     runList,
	"rm":     runRemove,
	"gc":     func(env Env, rest []string, _ func(string) rex.Backend) error { return runGCCmd(env, rest) },
	"agents": func(env Env, rest []string, _ func(string) rex.Backend) error { return runAgentsCmd(env, rest) },
	"send":   func(env Env, rest []string, _ func(string) rex.Backend) error { return runSendCmd(env, rest) },
	"agent":  func(env Env, _ []string, _ func(string) rex.Backend) error { return env.printAgent() },
	"pick":   runPickCmd,
	"init":   func(env Env, rest []string, _ func(string) rex.Backend) error { return runInitCmd(env, rest) },
}

func dispatch(env Env, cmd string, rest []string, backend func(string) rex.Backend) error {
	h, ok := commandHandlers[cmd]
	if !ok {
		return fmt.Errorf("unknown command %q (run rws --help)", cmd)
	}
	return h(env, rest, backend)
}

func runOpen(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, []string{"layout", "client"}, []string{"tab", "session"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws open DIR [--layout NAME] [--tab | --session] [--client ID]")
		}
		return err
	}
	openAs, err := openAsFlag(p)
	if err != nil {
		return err
	}
	dir, err := absDir(p.pos[0])
	if err != nil {
		return err
	}
	return env.openPlace(backend(p.vals["client"]), dir, startOpts{layout: p.vals["layout"], openAs: openAs, show: p.vals["client"] != ""}, true)
}

func runTab(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, nil, nil)
	if err != nil || len(p.pos) != 1 || len(p.extra) == 0 {
		if err == nil {
			err = errors.New("usage: rws tab DIR -- COMMAND")
		}
		return err
	}
	dir, err := absDir(p.pos[0])
	if err != nil {
		return err
	}
	return env.runInTab(backend(""), dir, p.extra)
}

func runNew(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, []string{"agent", "prompt", "base", "layout", "host", "sync"}, []string{"tab", "session"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws new NAME [--host LABEL] [--sync none|ignored|dirty] [--agent CLI] [--prompt TEXT] [--base REF] [--layout NAME] [--tab | --session]")
		}
		return err
	}
	openAs, err := openAsFlag(p)
	if err != nil {
		return err
	}
	s := startOpts{layout: p.vals["layout"], agent: p.vals["agent"], prompt: p.vals["prompt"], flags: p.extra, openAs: openAs}
	host := normalizeHost(p.vals["host"])
	if host != "" {
		return env.newRemoteWorktree(remoteNewOpts{
			host: host, from: ".", name: p.pos[0], base: p.vals["base"],
			syncMode: cmp.Or(p.vals["sync"], "ignored"), start: s,
		})
	}
	if p.vals["sync"] != "" {
		return errors.New("--sync requires --host")
	}
	return env.newWorktree(backend(""), ".", p.pos[0], p.vals["base"], s)
}

func runPR(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, []string{"agent", "prompt", "layout"}, []string{"tab", "session"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws pr NUMBER [--agent CLI] [--prompt TEXT] [--layout NAME] [--tab | --session]")
		}
		return err
	}
	openAs, err := openAsFlag(p)
	if err != nil {
		return err
	}
	s := startOpts{layout: p.vals["layout"], agent: p.vals["agent"], prompt: p.vals["prompt"], flags: p.extra, openAs: openAs}
	return env.pullRequest(backend(""), ".", p.pos[0], s)
}

func runList(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, []string{"host"}, []string{"json", "all"})
	if err != nil {
		return err
	}
	if p.vals["host"] != "" && p.bools["all"] {
		return errors.New("pass either --host or --all, not both")
	}
	return env.printWorktrees(backend(""), p.vals["host"], p.bools["all"], p.bools["json"])
}

func runRemove(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, []string{"host"}, []string{"force"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws rm NAME [--host LABEL] [--force]")
		}
		return err
	}
	if host := normalizeHost(p.vals["host"]); host != "" {
		return env.removeRemoteWorktree(host, p.pos[0], p.bools["force"])
	}
	return env.removeWorktree(backend(""), p.pos[0], p.bools["force"])
}

func runGCCmd(env Env, rest []string) error {
	p, err := parseFlags(rest, []string{"host"}, nil)
	if err != nil {
		return err
	}
	return env.runGC(p.vals["host"])
}

func runAgentsCmd(env Env, rest []string) error {
	p, err := parseFlags(rest, []string{"host"}, []string{"all", "json"})
	if err != nil {
		return err
	}
	if p.vals["host"] != "" && p.bools["all"] {
		return errors.New("pass either --host or --all, not both")
	}
	return env.printAgents(p.vals["host"], p.bools["all"], p.bools["json"])
}

func runSendCmd(env Env, rest []string) error {
	p, err := parseFlags(rest, []string{"timeout"}, []string{"wait-idle"})
	if err != nil || len(p.pos) < 2 {
		if err == nil {
			err = errors.New("usage: rws send TARGET TEXT [--wait-idle] [--timeout 5m]")
		}
		return err
	}
	timeout := 5 * time.Minute
	if raw := p.vals["timeout"]; raw != "" {
		if timeout, err = time.ParseDuration(raw); err != nil {
			return fmt.Errorf("invalid --timeout %q: %w", raw, err)
		}
	}
	return env.sendToAgent(p.pos[0], strings.Join(p.pos[1:], " "), p.bools["wait-idle"], timeout)
}

func runPickCmd(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, []string{"client"}, []string{"json"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws pick go|worktrees|sessions|agents|files|keys [--json] [--client ID]")
		}
		return err
	}
	return env.runPick(backend(p.vals["client"]), p.pos[0], p.bools["json"])
}

func runInitCmd(env Env, rest []string) error {
	p, err := parseFlags(rest, nil, []string{"skill"})
	if err != nil {
		return err
	}
	return env.runInit(p.bools["skill"])
}

const usageText = `rws - Rex workspace manager for local and remote worktrees, coding agents and popups.

Usage:
  rws open DIR [--layout NAME] [--tab | --session] [--client ID]
  rws tab DIR -- COMMAND...
  rws new NAME [--host LABEL] [--sync none|ignored|dirty] [--agent CLI] [--prompt TEXT] [--base REF] [--layout NAME] [--tab | --session] [-- FLAGS...]
  rws pr NUMBER [--agent CLI] [--prompt TEXT] [--layout NAME] [--tab | --session] [-- FLAGS...]
  rws ls [--host LABEL | --all] [--json]
  rws rm NAME [--host LABEL] [--force]
  rws gc --host LABEL
  rws agents [--host LABEL | --all] [--json]
  rws send TARGET TEXT [--wait-idle] [--timeout 5m]
  rws agent
  rws pick go|worktrees|sessions|agents|files|keys [--json] [--client ID]
  rws init [--skill]
`
