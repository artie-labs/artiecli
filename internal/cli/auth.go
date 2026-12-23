package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/artie-labs/artiecli/internal/client"
)

func (cli app) authCommand() *cobra.Command {
	return group("auth", "Save or remove the API key artie uses",
		&cobra.Command{
			Use:   "login",
			Short: "Check an API key and save it on this computer",
			Long: "Check an API key and save it on this computer.\n\n" +
				"Create a key in the Artie dashboard, then paste it when asked. A script can pipe it in instead.",
			Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error { return cli.login(cmd.Context()) },
		},
		&cobra.Command{
			Use:   "status",
			Short: "Show which API key is used and check that it works",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, _ []string) error { return cli.authStatus(cmd.Context()) },
		},
		&cobra.Command{
			Use:   "logout",
			Short: "Remove the saved API key",
			Args:  cobra.NoArgs,
			RunE:  func(*cobra.Command, []string) error { return cli.logout() },
		},
	)
}

func (cli app) login(ctx context.Context) error {
	// 1. Read the key.
	apiKey, err := cli.readAPIKey()
	if err != nil {
		return err
	}

	// 2. Check that the API accepts it.
	if err := cli.checkAPIKey(ctx, apiKey); err != nil {
		return err
	}

	// 3. Save it.
	path, err := saveAPIKey(apiKey)
	if err != nil {
		return err
	}
	if os.Getenv(apiKeyVariable) != "" {
		cli.note("%s is set, so it is used instead of the saved key.", apiKeyVariable)
	}
	_, err = fmt.Fprintf(cli.Out, "Logged in. The key is saved in %s\n", path)
	return err
}

func (cli app) readAPIKey() (string, error) {
	var secret string
	var err error
	if cli.ReadSecret != nil {
		_, _ = fmt.Fprint(cli.Err, "Artie API key (hidden while you type): ")
		secret, err = cli.ReadSecret()
		_, _ = fmt.Fprintln(cli.Err)
	} else {
		var piped []byte
		piped, err = io.ReadAll(cli.In)
		secret = string(piped)
	}
	if err != nil {
		return "", fmt.Errorf("failed to read the API key: %w", err)
	}

	apiKey := strings.TrimSpace(secret)
	if apiKey == "" {
		return "", errors.New("no API key was given")
	}
	return apiKey, nil
}

// checkAPIKey accepts a key that is limited to other scopes: the API knows it, it just can't read pipelines.
func (cli app) checkAPIKey(ctx context.Context, apiKey string) error {
	api, err := cli.clientFor(apiKey)
	if err != nil {
		return err
	}
	_, err = api.Do(ctx, http.MethodGet, "/pipelines", nil, nil)

	var httpError client.HTTPError
	if errors.As(err, &httpError) && httpError.StatusCode == http.StatusForbidden {
		cli.note("The API refused to list pipelines: %s. The key may be limited to other commands.", httpError.Message)
		return nil
	}
	return err
}

func (cli app) authStatus(ctx context.Context) error {
	key, err := findAPIKey()
	if err != nil {
		return err
	}
	if err := cli.checkAPIKey(ctx, key.value); err != nil {
		return fmt.Errorf("the API key from %s does not work: %w", key.source, err)
	}
	_, err = fmt.Fprintf(cli.Out, "Logged in with the API key from %s\n", key.source)
	return err
}

func (cli app) logout() error {
	path, err := removeAPIKey()
	if err != nil {
		return err
	}
	if os.Getenv(apiKeyVariable) != "" {
		cli.note("%s is still set, so commands keep using it.", apiKeyVariable)
	}
	_, err = fmt.Fprintf(cli.Out, "Logged out. No key is saved in %s\n", path)
	return err
}

func (cli app) note(format string, args ...any) {
	_, _ = fmt.Fprintf(cli.Err, "Note: "+format+"\n", args...)
}
