package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/artie-labs/artiecli/internal/operations"
)

type apiOptions struct {
	body        string
	yes         bool
	showSecrets bool
	asJSON      bool
}

func (cli app) apiCommand() *cobra.Command {
	var options apiOptions
	cmd := &cobra.Command{
		Use:   "api <operation> [name=value ...]",
		Short: "Call any operation of the Artie API",
		Example: "  artie api list backfill\n" +
			"  artie api pipeline_detail uuid=328eed03-a430-4547-98c8-6918003a88a0\n" +
			"  artie api pipeline_update_status uuid=328eed03-a430-4547-98c8-6918003a88a0 --body '{\"status\":\"paused\"}'",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return cli.callOperation(cmd.Context(), args[0], args[1:], options)
		},
	}
	cmd.Flags().StringVar(&options.body, "body", "", "request body as JSON, or @file to read it from a file")
	cmd.Flags().BoolVar(&options.showSecrets, "show-secrets", false, "allow an answer that can hold passwords or keys")
	cmd.Flags().BoolVar(&options.yes, "yes", false, "go ahead with an operation that needs confirming")
	addJSONFlag(cmd, &options.asJSON)
	cmd.AddCommand(cli.apiListCommand())
	return cmd
}

func (cli app) apiListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list [filter]",
		Short: "List the operations, or only those whose name contains the filter",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			filter := strings.ToLower(strings.Join(args, ""))
			matches := slices.DeleteFunc(slices.Clone(operations.All()), func(operation operations.Operation) bool {
				return !strings.Contains(operation.ID, filter)
			})
			if asJSON {
				return cli.printJSON(matches)
			}
			writer := tabwriter.NewWriter(cli.Out, 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(writer, "OPERATION\tMETHOD\tPATH\tSUMMARY")
			for _, operation := range matches {
				_, _ = fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", operation.ID, operation.Method, operation.Path, operation.Summary)
			}
			return writer.Flush()
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (cli app) callOperation(ctx context.Context, id string, values []string, options apiOptions) error {
	// 1. Check everything that can be wrong before anything is sent.
	index := slices.IndexFunc(operations.All(), func(operation operations.Operation) bool { return operation.ID == id })
	if index < 0 {
		return usageError{fmt.Errorf("unknown operation %q, run `artie api list` to see them all", id)}
	}
	operation := operations.All()[index]
	path, query, err := fillIn(operation, values)
	body, bodyErr := readBody(operation, options.body)
	if err := errors.Join(err, bodyErr); err != nil {
		return usageError{err}
	}
	if operation.ReturnsCredentials && !options.showSecrets {
		return usageError{fmt.Errorf("the answer to %s can hold passwords or keys, add --show-secrets to print it", id)}
	}
	if operation.NeedsConfirmation {
		if err := cli.confirm(fmt.Sprintf("%s: %s %s?", operation.Summary, operation.Method, path), options.yes); err != nil {
			return err
		}
	}

	// 2. Send it.
	api, err := cli.client()
	if err != nil {
		return err
	}
	answer, err := api.Do(ctx, operation.Method, path, query, body)
	if err != nil {
		return err
	}

	// 3. Print the answer.
	if len(answer) == 0 {
		cli.note("The API accepted it and there is nothing to show.")
		return nil
	}
	if options.asJSON {
		return cli.printBody(answer)
	}
	return cli.printJSON(json.RawMessage(answer))
}

// fillIn puts each name=value pair in the operation's path or query.
func fillIn(operation operations.Operation, pairs []string) (string, url.Values, error) {
	// 1. Place the values that were given.
	path, query := operation.Path, url.Values{}
	for _, pair := range pairs {
		name, value, _ := strings.Cut(pair, "=")
		index := slices.IndexFunc(operation.Parameters, func(parameter operations.Parameter) bool { return parameter.Name == name })
		if index < 0 {
			return "", nil, fmt.Errorf("%s does not take %q, write values as name=value", operation.ID, name)
		}
		if operation.Parameters[index].In != "path" {
			query.Add(name, value)
			continue
		}
		// These would reach another operation, past its checks. The API decodes an escaped slash before it routes.
		if slices.Contains([]string{"", ".", ".."}, value) || strings.Contains(value, "/") {
			return "", nil, fmt.Errorf("%s can't be %q", name, value)
		}
		if !strings.Contains(path, "{"+name+"}") {
			return "", nil, fmt.Errorf("%s was given more than once", name)
		}
		path = strings.Replace(path, "{"+name+"}", url.PathEscape(value), 1)
	}

	// 2. Find what is missing.
	for _, parameter := range operation.Parameters {
		missing := strings.Contains(path, "{"+parameter.Name+"}")
		if parameter.In == "query" {
			missing = parameter.Required && query.Get(parameter.Name) == ""
		}
		if missing {
			return "", nil, fmt.Errorf("%s needs %s=<value>", operation.ID, parameter.Name)
		}
	}
	return path, query, nil
}

func readBody(operation operations.Operation, body string) ([]byte, error) {
	if operation.Body == nil && body != "" {
		return nil, fmt.Errorf("%s takes no --body", operation.ID)
	}
	if operation.Body != nil && operation.Body.Required && body == "" {
		return nil, fmt.Errorf("%s needs --body, `artie api list %s --json` shows its fields", operation.ID, operation.ID)
	}
	if body == "" {
		if operation.Body != nil && operation.Body.Required {
			return nil, fmt.Errorf("%s needs --body", operation.ID)
		}
		return nil, nil
	}
	if operation.Body == nil {
		return nil, fmt.Errorf("%s takes no --body", operation.ID)
	}

	content := []byte(body)
	if path, isFile := strings.CutPrefix(body, "@"); isFile {
		var err error
		if content, err = os.ReadFile(path); err != nil {
			return nil, fmt.Errorf("failed to read --body: %w", err)
		}
	}
	if !json.Valid(content) {
		return nil, errors.New("--body is not valid JSON")
	}
	return content, nil
}
