// Command rws manages Rex sessions, tabs, git worktrees, coding agents and
// terminal popups.
package main

import (
	"fmt"
	"os"

	"github.com/RyanSaxe/rex-workspace/internal/cli"
)

var version = "dev"

func main() {
	if version != "dev" {
		cli.Version = version
	}
	if err := cli.Main(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
