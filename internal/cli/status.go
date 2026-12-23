package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// maxErrorLogs is the most the API returns in one call. It takes no start time, so older errors are dropped here.
const maxErrorLogs = 500

type errorLog struct {
	Service     string    `json:"service"`
	Schema      string    `json:"schema"`
	Table       string    `json:"table"`
	Message     string    `json:"message"`
	ErrorDetail string    `json:"errorDetail"`
	Timestamp   time.Time `json:"timestamp"`
	CreatedAt   time.Time `json:"createdAt"`
}

type usage struct {
	TableStats []struct {
		Count int `json:"count"`
	} `json:"tableStats"`
}

// errorGroup is one distinct error and how often it happened.
type errorGroup struct {
	Service string    `json:"service"`
	Table   string    `json:"table"`
	Detail  string    `json:"detail"`
	Count   int       `json:"count"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
}

type pipelineSummary struct {
	pipeline
	Tables        map[string]int `json:"tables"`
	Since         time.Time      `json:"since"`
	RowsProcessed int            `json:"rowsProcessed"`
	Errors        []errorGroup   `json:"errors"`
}

func (cli app) pipelinesErrorsCommand() *cobra.Command {
	var age time.Duration
	cmd := cli.pipelineCommand("errors", "Show recent errors, with repeats grouped", func(ctx context.Context, uuid string, asJSON bool) error {
		since := startOf(age)
		groups, err := cli.recentErrors(ctx, uuid, since)
		if err != nil {
			return err
		}
		if asJSON {
			return cli.printJSON(groups)
		}
		return cli.printErrors(groups, since)
	})
	addSinceFlag(cmd, &age)
	return cmd
}

func (cli app) pipelinesStatusCommand() *cobra.Command {
	var age time.Duration
	cmd := cli.pipelineCommand("status", "Summarize one pipeline: tables, rows processed and recent errors", func(ctx context.Context, uuid string, asJSON bool) error {
		summary, err := cli.summarize(ctx, uuid, startOf(age))
		if err != nil {
			return err
		}
		if asJSON {
			return cli.printJSON(summary)
		}
		return cli.printSummary(summary)
	})
	addSinceFlag(cmd, &age)
	return cmd
}

func addSinceFlag(cmd *cobra.Command, age *time.Duration) {
	cmd.Flags().DurationVar(age, "since", 24*time.Hour, "how far back to look, like 30m or 72h")
	checkArgs := cmd.Args
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if *age <= 0 {
			return errors.New("--since must be more than 0")
		}
		return checkArgs(cmd, args)
	}
}

func startOf(age time.Duration) time.Time {
	return time.Now().UTC().Add(-age).Truncate(time.Second)
}

func (cli app) recentErrors(ctx context.Context, uuid string, since time.Time) ([]errorGroup, error) {
	query := url.Values{"limit": {strconv.Itoa(maxErrorLogs)}}
	var logs itemList[errorLog]
	if _, err := cli.get(ctx, "/pipelines/"+uuid+"/error-logs", query, &logs); err != nil {
		return nil, err
	}

	// The API sorts by createdAt, so a full page that ends after since may have cut some off.
	if len(logs.Items) == maxErrorLogs && !logs.Items[maxErrorLogs-1].CreatedAt.Before(since) {
		cli.note("Only the latest %d errors were read, so older ones may be missing.", maxErrorLogs)
	}
	recent := slices.DeleteFunc(logs.Items, func(log errorLog) bool { return log.at().Before(since) })
	return groupErrors(recent), nil
}

// at is when the error happened. The API leaves timestamp empty when the service didn't report one.
func (log errorLog) at() time.Time {
	if log.Timestamp.IsZero() {
		return log.CreatedAt
	}
	return log.Timestamp
}

// groupErrors turns repeats of one error into a single entry. It keeps the API's order, newest first.
func groupErrors(logs []errorLog) []errorGroup {
	// Not nil, so --json prints [] when there are no errors.
	groups := []errorGroup{}
	positions := make(map[[3]string]int)
	for _, log := range logs {
		key := [3]string{log.Service, tableName(log.Schema, log.Table), cmp.Or(log.ErrorDetail, log.Message)}
		position, seen := positions[key]
		if !seen {
			position = len(groups)
			positions[key] = position
			groups = append(groups, errorGroup{Service: key[0], Table: key[1], Detail: key[2], First: log.at(), Last: log.at()})
		}
		group := &groups[position]
		group.Count++
		// An error can be reported late, so the order alone does not give the first and last.
		if log.at().Before(group.First) {
			group.First = log.at()
		}
		if log.at().After(group.Last) {
			group.Last = log.at()
		}
	}
	return groups
}

func (cli app) summarize(ctx context.Context, uuid string, since time.Time) (pipelineSummary, error) {
	// 1. Read the pipeline and count its tables by status.
	var detail pipelineDetail
	if _, err := cli.get(ctx, "/pipelines/"+uuid, nil, &detail); err != nil {
		return pipelineSummary{}, err
	}
	summary := pipelineSummary{pipeline: detail.pipeline, Tables: make(map[string]int), Since: since}
	for _, item := range detail.Tables {
		summary.Tables[cmp.Or(item.Status, "unknown")]++
	}

	// 2. Read its recent errors.
	groups, err := cli.recentErrors(ctx, uuid, since)
	if err != nil {
		return pipelineSummary{}, err
	}
	summary.Errors = groups

	// 3. Add up the rows it processed.
	window := url.Values{"from": {since.Format(time.RFC3339)}, "to": {startOf(0).Format(time.RFC3339)}}
	var stats usage
	if _, err := cli.get(ctx, "/pipelines/"+uuid+"/usage", window, &stats); err != nil {
		return pipelineSummary{}, err
	}
	for _, stat := range stats.TableStats {
		summary.RowsProcessed += stat.Count
	}
	return summary, nil
}

func (cli app) printSummary(summary pipelineSummary) error {
	_, _ = fmt.Fprintf(cli.Out, "%s (%s)\nStatus: %s\n", oneLine(summary.Name), summary.UUID, summary.Status)
	if summary.IsDeploying {
		_, _ = fmt.Fprintln(cli.Out, "A deploy is running")
	} else if summary.LastDeployError != "" {
		_, _ = fmt.Fprintf(cli.Out, "Last deploy failed: %s\n", oneLine(summary.LastDeployError))
	}
	for _, status := range slices.Sorted(maps.Keys(summary.Tables)) {
		_, _ = fmt.Fprintf(cli.Out, "Tables %s: %d\n", status, summary.Tables[status])
	}
	_, _ = fmt.Fprintf(cli.Out, "Rows processed since %s: %d\n", summary.Since.Format(time.RFC3339), summary.RowsProcessed)
	_, _ = fmt.Fprintln(cli.Out, "Alerts: not included, see app.artie.com")
	return cli.printErrors(summary.Errors, summary.Since)
}

func (cli app) printErrors(groups []errorGroup, since time.Time) error {
	for _, group := range groups {
		where := strings.TrimSpace(oneLine(group.Service) + " " + group.Table)
		_, _ = fmt.Fprintf(cli.Out, "x%d  %s  last %s\n    %s\n", group.Count, where, group.Last.Format(time.RFC3339), oneLine(group.Detail))
	}
	_, err := fmt.Fprintf(cli.Out, "%d distinct error(s) since %s\n", len(groups), since.Format(time.RFC3339))
	return err
}
