package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var snowflakeAccountPattern = regexp.MustCompile(`^[a-zA-Z0-9]+-[a-zA-Z0-9_]+$`)

type ExportLineageCommand struct {
	destination uuid.UUID
	account     string
	endpoint    string
}

func (command *ExportLineageCommand) ParseFlags(flags *flag.FlagSet, args []string) error {
	flags.TextVar(&command.destination, "destination-uuid", uuid.Nil, "Artie destination connector UUID")
	flags.StringVar(&command.account, "snowflake-account", "", "Send to Snowflake Horizon (ORG-ACCOUNT)")
	flags.StringVar(&command.endpoint, "endpoint", "", "Send to an OpenLineage HTTPS endpoint instead of stdout")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("failed to parse flags: %w", err)
	}
	if flags.NArg() != 0 || command.destination == uuid.Nil {
		return fmt.Errorf("expected --destination-uuid UUID and no positional arguments")
	}
	if command.account != "" {
		if command.endpoint != "" {
			return fmt.Errorf("use either --snowflake-account or --endpoint")
		}
		if !snowflakeAccountPattern.MatchString(command.account) {
			return fmt.Errorf("expected --snowflake-account ORG-ACCOUNT")
		}
		host := strings.ReplaceAll(strings.ToLower(command.account), "_", "-")
		command.endpoint = "https://" + host + ".snowflakecomputing.com/api/v2/lineage/external-lineage"
	} else if command.endpoint != "" {
		endpoint, err := url.Parse(command.endpoint)
		if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.Fragment != "" {
			return fmt.Errorf("expected an HTTPS endpoint without credentials or a fragment")
		}
	}
	return nil
}

type lineagePage struct {
	Available bool              `json:"available"`
	SyncedAt  time.Time         `json:"syncedAt"`
	Events    []json.RawMessage `json:"events"`
	Total     int               `json:"total"`
}

func (command ExportLineageCommand) Execute(ctx context.Context, client ArtieClient) error {
	token := os.Getenv("OPENLINEAGE_API_KEY")
	if command.account != "" {
		token = os.Getenv("SNOWFLAKE_TOKEN")
		if token == "" {
			return fmt.Errorf("set SNOWFLAKE_TOKEN to a Snowflake programmatic access token")
		}
	}
	var syncedAt time.Time
	var total int
	for offset := 0; ; {
		path := fmt.Sprintf("/data-catalog/openlineage?destinationUUID=%s&offset=%d", command.destination, offset)
		pageCtx, cancel := context.WithTimeout(ctx, time.Minute)
		data, err := client.doRequest(pageCtx, http.MethodGet, path, nil)
		cancel()
		if err != nil {
			return fmt.Errorf("fetch events at offset %d: %w", offset, err)
		}
		var page lineagePage
		if err := json.Unmarshal(data, &page); err != nil {
			return fmt.Errorf("decode catalog page: %w", err)
		}
		if !page.Available || page.SyncedAt.IsZero() {
			return fmt.Errorf("no synced catalog available")
		}
		if offset == 0 {
			syncedAt, total = page.SyncedAt, page.Total
			if total == 0 {
				return fmt.Errorf("no visible Artie mappings for destination %s", command.destination)
			}
		}
		if !syncedAt.Equal(page.SyncedAt) || page.Total != total || len(page.Events) == 0 || offset+len(page.Events) > total {
			return fmt.Errorf("catalog changed or returned an inconsistent page after %d events, restart the export", offset)
		}
		for _, event := range page.Events {
			if err := command.emit(ctx, event, token); err != nil {
				return fmt.Errorf("export stopped after %d of %d events: %w", offset, total, err)
			}
			offset++
		}
		if offset == total {
			return nil
		}
	}
}

func (command ExportLineageCommand) emit(ctx context.Context, event json.RawMessage, token string) error {
	if command.endpoint == "" {
		return json.NewEncoder(os.Stdout).Encode(event)
	}
	if command.account != "" {
		var body map[string]any
		decoder := json.NewDecoder(bytes.NewReader(event))
		decoder.UseNumber()
		if err := decoder.Decode(&body); err != nil {
			return err
		}
		outputs, _ := body["outputs"].([]any)
		if len(outputs) != 1 {
			return fmt.Errorf("expected a single output dataset")
		}
		output, _ := outputs[0].(map[string]any)
		if output["namespace"] != "artie://snowflake/"+command.destination.String() {
			return fmt.Errorf("output does not match the requested Snowflake connector")
		}
		output["namespace"] = "snowflake://" + strings.ToUpper(command.account)
		var err error
		event, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, command.endpoint, bytes.NewReader(event))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if command.account != "" {
		req.Header.Set("X-Snowflake-Authorization-Token-Type", "PROGRAMMATIC_ACCESS_TOKEN")
	}
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if command.account != "" && resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("Snowflake returned HTTP 403: check INGEST LINEAGE and access to the target objects")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("lineage endpoint returned HTTP %d (%s)", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}
