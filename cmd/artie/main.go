package main

import (
	"context"
	"os"

	"golang.org/x/term"

	"github.com/artie-labs/artiecli/internal/cli"
)

// GoReleaser sets version when it builds a release.
var version = "dev"

func main() {
	stdin, stderr := int(os.Stdin.Fd()), int(os.Stderr.Fd())
	os.Exit(cli.Run(context.Background(), os.Args[1:], version, cli.Terminal{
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
