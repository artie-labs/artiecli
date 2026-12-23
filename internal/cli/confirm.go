package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

var errNeedsYes = errors.New("this needs confirming, add --yes to go ahead")

// addYesFlag refuses a command that nobody can confirm before it sends anything, even a lookup.
func (cli app) addYesFlag(cmd *cobra.Command, yes *bool) {
	cmd.Flags().BoolVar(yes, "yes", false, "go ahead without asking")
	checkArgs := cmd.Args
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if !*yes && !cli.IsInteractive {
			return errNeedsYes
		}
		return checkArgs(cmd, args)
	}
}

func (cli app) confirm(question string, yes bool) error {
	if yes {
		return nil
	}
	if !cli.IsInteractive {
		return usageError{errNeedsYes}
	}
	_, _ = fmt.Fprintf(cli.Err, "%s [y/N] ", question)
	answer, err := bufio.NewReader(cli.In).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("failed to read your answer: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	default:
		return usageError{errors.New("cancelled, nothing was changed")}
	}
}
