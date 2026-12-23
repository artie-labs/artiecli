package main

import (
	"cmp"
	"context"
	"os"
	"runtime/debug"

	"golang.org/x/term"

	"github.com/artie-labs/artiecli/internal/cli"
)

// GoReleaser sets version when it builds a release.
var version = "dev"

func main() {
	stdin, stderr := int(os.Stdin.Fd()), int(os.Stderr.Fd())
	os.Exit(cli.Run(context.Background(), os.Args[1:], buildVersion(), cli.Terminal{
		In:  os.Stdin,
		Out: os.Stdout,
		Err: os.Stderr,
		// Prompts go to stderr, so a person needs both ends.
		IsInteractive: term.IsTerminal(stdin) && term.IsTerminal(stderr),
		ReadSecret: func() (string, error) {
			secret, err := term.ReadPassword(stdin)
			return string(secret), err
		},
	}))
}

// buildVersion covers `go install`, which records the module's version but can't set the variable.
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if version != "dev" || !ok {
		return version
	}
	return cmp.Or(info.Main.Version, version)
}
