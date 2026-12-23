package cli

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type pipeline struct {
	UUID            string    `json:"uuid"`
	Name            string    `json:"name"`
	Status          string    `json:"status"`
	SourceType      string    `json:"sourceType"`
	CreatedAt       time.Time `json:"createdAt"`
	IsDeploying     bool      `json:"isDeploying"`
	LastDeployError string    `json:"lastDeployError"`
}

type itemList[Item any] struct {
	Items []Item `json:"items"`
}

type pipelineDetail struct {
	pipeline
	Tables []table `json:"tables"`
}

type table struct {
	UUID   string `json:"uuid"`
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Status string `json:"status"`
	// DisableReplication is true when only the table's history copy is replicated.
	DisableReplication bool `json:"disableReplication"`
}

func (cli app) pipelinesCommand() *cobra.Command {
	return group("pipelines", "List, inspect and change pipelines",
		cli.pipelinesListCommand(),
		cli.pipelinesGetCommand(),
		cli.pipelinesStatusCommand(),
		cli.pipelinesErrorsCommand(),
		cli.pipelinesPauseCommand(),
		cli.pipelinesResumeCommand(),
		cli.pipelinesBackfillCommand(),
	)
}

func (cli app) pipelinesListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List every pipeline",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var list itemList[pipeline]
			body, err := cli.get(cmd.Context(), "/pipelines", nil, &list)
			if err != nil {
				return err
			}
			if asJSON {
				return cli.printBody(body)
			}
			return cli.printPipelines(list.Items)
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (cli app) printPipelines(pipelines []pipeline) error {
	writer := tabwriter.NewWriter(cli.Out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(writer, "NAME\tSTATUS\tSOURCE\tUUID")
	for _, item := range pipelines {
		_, _ = fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", oneLine(item.Name), item.Status, item.SourceType, item.UUID)
	}
	return writer.Flush()
}

// pipelineCommand builds a command that works on one pipeline, given by name or uuid.
func (cli app) pipelineCommand(name, short string, run func(ctx context.Context, uuid string, asJSON bool) error) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   name + " <name or uuid>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			uuid, err := cli.findPipeline(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return run(cmd.Context(), uuid, asJSON)
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (cli app) pipelinesGetCommand() *cobra.Command {
	return cli.pipelineCommand("get", "Show one pipeline and its tables", func(ctx context.Context, uuid string, asJSON bool) error {
		var detail pipelineDetail
		body, err := cli.get(ctx, "/pipelines/"+uuid, nil, &detail)
		if err != nil {
			return err
		}
		if asJSON {
			return cli.printBody(body)
		}
		return cli.printPipeline(detail)
	})
}

func (cli app) printPipeline(detail pipelineDetail) error {
	writer := tabwriter.NewWriter(cli.Out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(writer, "Name:\t%s\nUUID:\t%s\nStatus:\t%s\nSource:\t%s\n\n",
		oneLine(detail.Name), detail.UUID, detail.Status, detail.SourceType)
	_, _ = fmt.Fprintln(writer, "TABLE\tSTATUS\tUUID")
	for _, item := range detail.Tables {
		_, _ = fmt.Fprintf(writer, "%s\t%s\t%s\n", tableName(item.Schema, item.Name), item.Status, item.UUID)
	}
	return writer.Flush()
}

// findPipeline turns a uuid or an exact name, in any case, into a uuid. Names are not unique, so two matches are an
// error rather than a guess.
func (cli app) findPipeline(ctx context.Context, reference string) (string, error) {
	if uuidPattern.MatchString(reference) {
		return reference, nil
	}
	var list itemList[pipeline]
	if _, err := cli.get(ctx, "/pipelines", nil, &list); err != nil {
		return "", err
	}

	var matches []pipeline
	var similar []string
	for _, item := range list.Items {
		if strings.EqualFold(item.Name, reference) {
			matches = append(matches, item)
		} else if strings.Contains(strings.ToLower(item.Name), strings.ToLower(reference)) {
			similar = append(similar, oneLine(item.Name))
		}
	}

	switch len(matches) {
	case 0:
		return "", fmt.Errorf("no pipeline is named %q, similar names: %s", reference, cmp.Or(strings.Join(similar, ", "), "none"))
	case 1:
		return matches[0].UUID, nil
	default:
		var lines strings.Builder
		for _, item := range matches {
			fmt.Fprintf(&lines, "\n  %s  %s, created %s", item.UUID, cmp.Or(item.Status, "unknown"), item.CreatedAt.Format(time.DateOnly))
		}
		return "", fmt.Errorf("%d pipelines are named %q, use one of these uuids instead:%s", len(matches), reference, lines.String())
	}
}

func tableName(schema, name string) string {
	if schema == "" {
		return oneLine(name)
	}
	return oneLine(schema + "." + name)
}

func addJSONFlag(cmd *cobra.Command, asJSON *bool) {
	cmd.Flags().BoolVar(asJSON, "json", false, "print JSON instead of text")
}
