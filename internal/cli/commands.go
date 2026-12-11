package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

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

func dispatch(env Env, cmd string, rest []string, backend func(string) rex.Backend) error {
	switch cmd {
	case "open":
		return runOpen(env, rest, backend)
	case "tab":
		return runTab(env, rest, backend)
	case "new":
		return runNew(env, rest, backend)
	case "pr":
		return runPR(env, rest, backend)
	case "ls":
		return runList(env, rest, backend)
	case "rm":
		return runRemove(env, rest, backend)
	case "agent":
		return env.printAgent()
	case "pick":
		return runPickCmd(env, rest, backend)
	default:
		return fmt.Errorf("unknown command %q (run rws --help)", cmd)
	}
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
	p, err := parseFlags(rest, []string{"agent", "prompt", "base", "layout"}, []string{"tab", "session"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws new NAME [--agent CLI] [--prompt TEXT] [--base REF] [--layout NAME] [--tab | --session] [-- FLAGS...]")
		}
		return err
	}
	openAs, err := openAsFlag(p)
	if err != nil {
		return err
	}
	s := startOpts{layout: p.vals["layout"], agent: p.vals["agent"], prompt: p.vals["prompt"], flags: p.extra, openAs: openAs}
	return env.newWorktree(backend(""), ".", p.pos[0], p.vals["base"], s)
}

func runPR(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, []string{"agent", "prompt", "layout"}, []string{"tab", "session"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws pr NUMBER [--agent CLI] [--prompt TEXT] [--layout NAME] [--tab | --session] [-- FLAGS...]")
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
	p, err := parseFlags(rest, nil, []string{"json"})
	if err != nil {
		return err
	}
	return env.printWorktrees(backend(""), p.bools["json"])
}

func runRemove(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, nil, []string{"force"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws rm NAME [--force]")
		}
		return err
	}
	return env.removeWorktree(backend(""), p.pos[0], p.bools["force"])
}

func runPickCmd(env Env, rest []string, backend func(string) rex.Backend) error {
	p, err := parseFlags(rest, []string{"client"}, []string{"json"})
	if err != nil || len(p.pos) != 1 {
		if err == nil {
			err = errors.New("usage: rws pick go|worktrees|sessions|agents|keys [--json] [--client ID]")
		}
		return err
	}
	return env.runPick(backend(p.vals["client"]), p.pos[0], p.bools["json"])
}

const usageText = `rws — Rex workspace manager for sessions, worktrees, coding agents and popups.

Usage:
  rws open DIR [--layout NAME] [--tab | --session] [--client ID]
  rws tab DIR -- COMMAND...
  rws new NAME [--agent CLI] [--prompt TEXT] [--base REF] [--layout NAME] [--tab | --session] [-- FLAGS...]
  rws pr NUMBER [--agent CLI] [--prompt TEXT] [--layout NAME] [--tab | --session] [-- FLAGS...]
  rws ls [--json]
  rws rm NAME [--force]
  rws agent
  rws pick go|worktrees|sessions|agents|keys [--json] [--client ID]
`
