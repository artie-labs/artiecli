package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

type pipeline struct {
	UUID       string `json:"uuid"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	SourceType string `json:"sourceType"`
}

type itemList[Item any] struct {
	Items []Item `json:"items"`
}

func (cli app) pipelinesCommand() *cobra.Command {
	return group("pipelines", "List and inspect pipelines", cli.pipelinesListCommand())
}

func (cli app) pipelinesListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List every pipeline",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var list itemList[pipeline]
			body, err := cli.get(cmd.Context(), "/pipelines", &list)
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
		_, _ = fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", item.Name, item.Status, item.SourceType, item.UUID)
	}
	return writer.Flush()
}

func addJSONFlag(cmd *cobra.Command, asJSON *bool) {
	cmd.Flags().BoolVar(asJSON, "json", false, "print JSON instead of text")
}
