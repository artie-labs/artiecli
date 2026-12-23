package main

import (
	"context"
	"os"
	"os/signal"

	"golang.org/x/term"

	"github.com/artie-labs/artiecli/internal/cli"
)

// GoReleaser sets version when it builds a release.
var version = "dev"

func main() {
	stdin := int(os.Stdin.Fd())
	terminal := cli.Terminal{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}
	// Prompts go to stderr, so a person needs both ends.
	terminal.IsInteractive = term.IsTerminal(stdin) && term.IsTerminal(int(os.Stderr.Fd()))
	if term.IsTerminal(stdin) {
		terminal.ReadSecret = func() (string, error) { return readSecret(stdin) }
	}
	os.Exit(cli.Run(context.Background(), os.Args[1:], version, terminal))
}

// readSecret restores the terminal on Ctrl-C, which would otherwise leave it hiding everything typed afterwards.
func readSecret(stdin int) (string, error) {
	before, err := term.GetState(stdin)
	if err != nil {
		return "", err
	}
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	defer signal.Stop(interrupted)
	go func() {
		<-interrupted
		_ = term.Restore(stdin, before)
		os.Exit(130)
	}()

	secret, err := term.ReadPassword(stdin)
	return string(secret), err
}
