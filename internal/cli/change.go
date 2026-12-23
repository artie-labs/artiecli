package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// These match the pipeline statuses the API accepts.
const (
	statusPaused  = "paused"
	statusRunning = "running"
)

type statusChange struct {
	Pipeline pipeline `json:"pipeline"`
}

type backfillRequest struct {
	TableUUIDs []string `json:"tableUUIDs"`
	// BeforeBackfill is always empty, which keeps the rows already in the destination.
	BeforeBackfill string `json:"beforeBackfill"`
}

func (cli app) pipelinesPauseCommand() *cobra.Command {
	var yes bool
	cmd := cli.pipelineCommand("pause", "Pause a pipeline", func(ctx context.Context, uuid string, asJSON bool) error {
		var detail pipelineDetail
		if _, err := cli.get(ctx, "/pipelines/"+uuid, nil, &detail); err != nil {
			return err
		}
		if err := cli.confirm(fmt.Sprintf("Pause %s?", oneLine(detail.Name)), yes); err != nil {
			return err
		}
		return cli.setStatus(ctx, uuid, statusPaused, asJSON)
	})
	cli.addYesFlag(cmd, &yes)
	return cmd
}

func (cli app) pipelinesResumeCommand() *cobra.Command {
	return cli.pipelineCommand("resume", "Resume a paused pipeline", func(ctx context.Context, uuid string, asJSON bool) error {
		return cli.setStatus(ctx, uuid, statusRunning, asJSON)
	})
}

func (cli app) setStatus(ctx context.Context, uuid, status string, asJSON bool) error {
	answer, err := cli.post(ctx, "/pipelines/"+uuid+"/status", map[string]string{"status": status})
	if err != nil {
		return err
	}
	if asJSON {
		return cli.printBody(answer)
	}
	var change statusChange
	if err := json.Unmarshal(answer, &change); err != nil {
		return fmt.Errorf("the status was changed, but the API's answer can't be read: %w", err)
	}
	_, err = fmt.Fprintf(cli.Out, "%s is now %s, and the change is being deployed\n", oneLine(change.Pipeline.Name), change.Pipeline.Status)
	return err
}

func (cli app) pipelinesBackfillCommand() *cobra.Command {
	var yes bool
	var wanted []string
	cmd := cli.pipelineCommand("backfill", "Copy whole tables again, keeping the rows already in the destination", func(ctx context.Context, uuid string, asJSON bool) error {
		// 1. Find the tables.
		var detail pipelineDetail
		if _, err := cli.get(ctx, "/pipelines/"+uuid, nil, &detail); err != nil {
			return err
		}
		uuids, names, err := findTables(detail.Tables, wanted)
		if err != nil {
			return err
		}

		// 2. Ask, then send.
		if err := cli.confirm(fmt.Sprintf("Backfill %s in %s?", names, oneLine(detail.Name)), yes); err != nil {
			return err
		}
		if _, err := cli.post(ctx, "/pipelines/"+uuid+"/backfill", backfillRequest{TableUUIDs: uuids}); err != nil {
			return err
		}

		// 3. The API has no answer body, so --json leaves stdout empty.
		if asJSON {
			return nil
		}
		_, err = fmt.Fprintf(cli.Out, "Queued a backfill of %s\n", names)
		return err
	})
	cmd.Flags().StringSliceVar(&wanted, "tables", nil, "tables to copy again, by name, schema.name or uuid: a,b")
	checkArgs := cmd.Args
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if len(wanted) == 0 {
			return errors.New("say which tables to backfill with --tables a,b")
		}
		return checkArgs(cmd, args)
	}
	cli.addYesFlag(cmd, &yes)
	return cmd
}

// findTables turns each name into one table. The same name can exist in two schemas, so that is an error, not a guess.
func findTables(tables []table, wanted []string) (uuids []string, names string, err error) {
	var found []string
	for _, reference := range wanted {
		var matches []table
		for _, item := range tables {
			if strings.EqualFold(item.UUID, reference) || slices.Contains([]string{item.Name, item.Schema + "." + item.Name}, reference) {
				matches = append(matches, item)
			}
		}

		switch len(matches) {
		case 0:
			return nil, "", fmt.Errorf("the pipeline has no table named %q", reference)
		case 1:
			label, err := backfillLabel(matches[0])
			if err != nil {
				return nil, "", err
			}
			if !slices.Contains(uuids, matches[0].UUID) {
				uuids = append(uuids, matches[0].UUID)
				found = append(found, label)
			}
		default:
			var options []string
			for _, match := range matches {
				options = append(options, tableName(match.Schema, match.Name))
			}
			return nil, "", fmt.Errorf("%d tables are named %q, use one of: %s", len(matches), reference, strings.Join(options, ", "))
		}
	}
	return uuids, strings.Join(found, ", "), nil
}

// backfillLabel refuses a table the API would skip, because it answers with success as long as one other table starts.
func backfillLabel(item table) (string, error) {
	name := tableName(item.Schema, item.Name)
	switch item.Status {
	case "ready_to_backfill", "backfilling":
		return "", fmt.Errorf("%s is already backfilling, nothing was changed", name)
	case statusPaused:
		if item.DisableReplication {
			return "", fmt.Errorf("%s is paused while its history table is not, so it can't be backfilled, nothing was changed", name)
		}
		return name + " (paused, this resumes it)", nil
	default:
		return name, nil
	}
}

func (cli app) post(ctx context.Context, path string, body any) ([]byte, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to encode the request: %w", err)
	}
	api, err := cli.client()
	if err != nil {
		return nil, err
	}
	return api.Do(ctx, http.MethodPost, path, nil, encoded)
}
