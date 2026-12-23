// Package cli defines the artie command and its subcommands.
package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/artie-labs/artiecli/internal/client"
)

const (
	exitOK     = 0
	exitFailed = 1
	// exitUsage means the command was typed wrong or not confirmed, and nothing was sent.
	exitUsage = 2
)

// Terminal is where a command reads and writes. Answers go to Out; errors and prompts go to Err, so piping Out into
// another program never mixes them.
type Terminal struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
	// IsInteractive is true when a person can see a prompt and answer it.
	IsInteractive bool
	// ReadSecret reads one line from a person without showing it. It is nil when In is not a terminal.
	ReadSecret func() (string, error)
}

type app struct {
	Terminal
	version string
}

// Run executes one command line and returns the process exit code.
func Run(ctx context.Context, args []string, version string, terminal Terminal) int {
	cli := app{Terminal: terminal, version: version}

	// Cobra checks the command name, flags and arguments before this hook, so an error without it is a usage error.
	// Flags marked as required are checked after it, so check those in Args instead.
	started := false
	root := &cobra.Command{
		Use:              "artie",
		Short:            "Work with your Artie pipelines from the terminal (artie.com)",
		Version:          version,
		SilenceErrors:    true,
		SilenceUsage:     true,
		PersistentPreRun: func(*cobra.Command, []string) { started = true },
	}
	root.SetArgs(args)
	root.SetOut(terminal.Out)
	root.SetErr(terminal.Err)
	root.AddCommand(cli.apiCommand(), cli.authCommand(), cli.pipelinesCommand())

	err := root.ExecuteContext(ctx)
	if err == nil {
		return exitOK
	}
	_, _ = fmt.Fprintf(terminal.Err, "artie: %s\n", printable(err.Error()))

	if !started {
		return exitUsage
	}
	if errors.As(err, new(usageError)) {
		return exitUsage
	}
	return exitFailed
}

// usageError is a mistake or a missing confirmation that only shows once the command runs. Nothing was sent.
type usageError struct{ error }

// group builds a command that only holds subcommands. Cobra would print help and exit 0 for a mistyped subcommand.
func group(use, short string, subcommands ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(subcommands...)
	return cmd
}

func (cli app) client() (client.Client, error) {
	key, err := findAPIKey()
	if err != nil {
		return client.Client{}, err
	}
	return cli.clientFor(key.value)
}

func (cli app) clientFor(apiKey string) (client.Client, error) {
	return client.New(cmp.Or(os.Getenv("ARTIE_API_URL"), "https://api.artie.com"), apiKey, cli.version)
}

// get reads one resource into response, and also returns the API's own JSON for --json.
func (cli app) get(ctx context.Context, path string, query url.Values, response any) ([]byte, error) {
	api, err := cli.client()
	if err != nil {
		return nil, err
	}
	body, err := api.Do(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, response); err != nil {
		return nil, fmt.Errorf("failed to read the API's answer from %s: %w", path, err)
	}
	return body, nil
}

// printBody prints the API's own JSON, untouched.
func (cli app) printBody(body []byte) error {
	_, err := fmt.Fprintf(cli.Out, "%s\n", body)
	return err
}

func (cli app) printJSON(value any) error {
	encoder := json.NewEncoder(cli.Out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// printable stops text from the API from sending control codes to the terminal.
func printable(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\n' {
			return ' '
		}
		return char
	}, text)
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(printable(text)), " ")
}
