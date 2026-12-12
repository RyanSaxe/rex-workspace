// Top-level usage summary and per-subcommand help text for rws.
package cli

func helpFor(cmd string) string {
	if h, ok := subcommandHelp[cmd]; ok {
		return h
	}
	return usageText
}

const usageText = `rws - Rex workspace manager for local and remote worktrees, coding agents and popups.

Usage:
  rws open DIR [--layout NAME] [--tab | --session] [--client ID]
  rws tab DIR -- COMMAND [ARGS...]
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
  rws version

Run "rws <command> --help" for command details.
`

var subcommandHelp = map[string]string{
	"open": `rws open - Focus an existing Rex place for DIR or create a new one.

Usage:
  rws open DIR [--layout NAME] [--tab | --session] [--client ID]

Flags:
  --layout NAME   Pane layout to run (default: config.toml layout, else "agent")
  --tab           Open worktrees as a named tab in the project session
  --session       Open in its own Rex session
  --client ID     Focus this Rex app client ID

Examples:
  rws open ~/Projects/api
  rws open . --layout dev --session
`,
	"tab": `rws tab - Run a command in a new tab inside DIR's Rex place.

Usage:
  rws tab DIR -- COMMAND [ARGS...]

Examples:
  rws tab . -- go test ./...
  rws tab ~/Projects/api -- htop
`,
	"new": `rws new - Create a local or remote git worktree and open a workspace.

Usage:
  rws new NAME [--host LABEL] [--sync none|ignored|dirty] [--agent CLI] [--prompt TEXT] [--base REF] [--layout NAME] [--tab | --session] [-- FLAGS...]

Flags:
  --host LABEL    Provision on a remote Rex host instead of locally
  --sync MODE     Files synced to remote host: none, ignored (default), or dirty
  --agent CLI     Coding agent to launch (default: config.toml agent)
  --prompt TEXT   Initial prompt passed to the agent
  --base REF      Git base ref for the new branch (default: HEAD)
  --layout NAME   Pane layout to run (default: config.toml layout, else "agent")
  --tab           Open as a named tab in the project session
  --session       Open in its own Rex session
  -- FLAGS...     Extra flags forwarded directly to the agent command

Examples:
  rws new fix-auth --agent claude --prompt "Fix 401 refresh loop"
  rws new bench-gpu --host gpu --sync dirty -- --effort high
`,
	"pr": `rws pr - Check out a GitHub pull request into a worktree and open a workspace.

Usage:
  rws pr NUMBER [--agent CLI] [--prompt TEXT] [--layout NAME] [--tab | --session] [-- FLAGS...]

Flags:
  --agent CLI     Coding agent to launch (default: config.toml agent)
  --prompt TEXT   Initial prompt passed to the agent
  --layout NAME   Pane layout to run (default: config.toml layout, else "agent")
  --tab           Open as a named tab in the project session
  --session       Open in its own Rex session
  -- FLAGS...     Extra flags forwarded directly to the agent command

Examples:
  rws pr 247
  rws pr 247 --prompt "Review and run tests"
`,
	"ls": `rws ls - List git worktrees and live Rex agent states.

Usage:
  rws ls [--host LABEL | --all] [--json]

Flags:
  --host LABEL    Query a single Rex host (use "local" for the local server)
  --all           Query local and every configured remote Rex host
  --json          Output structured JSON

Examples:
  rws ls
  rws ls --all --json
`,
	"rm": `rws rm - Remove a worktree, its merged branch, and its Rex place.

Usage:
  rws rm NAME [--host LABEL] [--force]

Flags:
  --host LABEL    Remove the worktree on a remote Rex host
  --force         Remove even with uncommitted changes or an unmerged branch

Examples:
  rws rm fix-auth
  rws rm myrepo/bench-gpu --host gpu --force
`,
	"gc": `rws gc - Prune unused cached clones on a remote Rex host.

Usage:
  rws gc --host LABEL

Flags:
  --host LABEL    Remote Rex host label (required)

Examples:
  rws gc --host gpu
`,
	"agents": `rws agents - List active coding agents reporting Rex program_status.

Usage:
  rws agents [--host LABEL | --all] [--json]

Flags:
  --host LABEL    Query a single Rex host (use "local" for the local server)
  --all           Query local and every configured remote Rex host
  --json          Output structured JSON

Examples:
  rws agents --all
  rws agents --host gpu --json
`,
	"send": `rws send - Send text and Enter to a local or remote Rex pane.

Usage:
  rws send TARGET TEXT [--wait-idle] [--timeout 5m]

Flags:
  --wait-idle     Wait until target reports idle, done, blocked, or error
  --timeout DUR   Maximum time to wait with --wait-idle (default: 5m)

Examples:
  rws send myrepo/fix-auth "Run go test ./..."
  rws send gpu:myrepo/bench "Summarize latency" --wait-idle --timeout 10m
`,
	"agent": `rws agent - Print the configured agent's command, model, and effort level.

Usage:
  rws agent

Examples:
  rws agent
`,
	"pick": `rws pick - Open a fuzzy popup or print Rex command-palette JSON.

Usage:
  rws pick go|worktrees|sessions|agents|files|keys [--json] [--client ID]

Flags:
  --json          Print palette items as JSON (supports go, worktrees, agents)
  --client ID     Focus this Rex app client ID on selection

Examples:
  rws pick go
  rws pick agents --json
`,
	"init": `rws init - Install Rex Lua plugin, starter config.toml, and optional agent skill.

Usage:
  rws init [--skill]

Flags:
  --skill         Also write ~/.agents/skills/rws/SKILL.md

Examples:
  rws init
  rws init --skill
`,
	"version": `rws version - Print the rws version.

Usage:
  rws version
  rws --version
`,
}
