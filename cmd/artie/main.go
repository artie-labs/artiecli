package main

import (
	"context"
	"os"

	"github.com/artie-labs/artiecli/internal/cli"
)

// GoReleaser sets version when it builds a release.
var version = "dev"

func main() {
	os.Exit(cli.Run(context.Background(), os.Args[1:], version, cli.Terminal{Out: os.Stdout, Err: os.Stderr}))
}
