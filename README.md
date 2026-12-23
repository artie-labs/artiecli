# Artie CLI

`artie` is the command line for [artie.com](https://www.artie.com), the real-time database replication service. Use it to check and change your pipelines from a terminal, a script or a coding agent.

## Install

macOS and Linux, from the [latest release](https://github.com/artie-labs/artiecli/releases/latest):

```bash
curl -fsSL "https://github.com/artie-labs/artiecli/releases/latest/download/artie_$(uname -s)_$(uname -m | sed s/aarch64/arm64/).tar.gz" | tar -xz artie
sudo mkdir -p /usr/local/bin
sudo install artie /usr/local/bin/artie
artie --version
```

Or, with Go:

```bash
go install github.com/artie-labs/artiecli/cmd/artie@latest
```

## Log in

Create an API key in the Artie dashboard, then:

```bash
artie auth login    # asks for the key, checks it and saves it in a file only you can read
artie auth status
artie auth logout
```

In a script or CI job, set `ARTIE_API_KEY` instead. It wins over a saved key.

## Everyday commands

A pipeline can be given by name or by uuid.

```bash
artie pipelines list
artie pipelines get orders
artie pipelines status orders                  # tables, rows processed and errors in the last 24 hours
artie pipelines errors orders --since 72h      # recent errors, with repeats grouped
artie pipelines pause orders
artie pipelines resume orders
artie pipelines backfill orders --tables customers,archive.items
```

`backfill` keeps the rows already in the destination. `status` does not include alerts, which are in the dashboard.

## Every other operation

`artie api` reaches everything in the [Artie API](https://github.com/artie-labs/artie-api-spec).

```bash
artie api list                                 # every operation
artie api list backfill                        # only those with "backfill" in the name
artie api pipeline_usage uuid=UUID from=2026-01-01T00:00:00Z to=2026-01-02T00:00:00Z
artie api pipeline_update_status uuid=UUID --body '{"status":"paused"}'
artie api pipeline_update_tables uuid=UUID --body @tables.json
```

`pipeline_update_tables` only saves the change, so call `pipeline_start` afterwards to deploy it.

An operation whose answer can hold passwords or keys needs `--show-secrets`.

## In scripts

- `--json` prints JSON. It is the API's own answer, except for `status` and `errors`, which are summaries, and `artie api list`, which is built into the CLI.
- Answers go to stdout and errors to stderr, so `artie pipelines list --json | jq '.items[].name'` never mixes them.
- `pipelines pause`, `pipelines backfill` and every `artie api` operation marked `needsConfirmation` in `artie api list --json` ask first. A script has to pass `--yes`. Other operations run straight away, including `pipeline_update_status`.
- An operation with nothing to return leaves stdout empty, even with `--json`. Check the exit code.

| Exit code | Meaning |
|---|---|
| 0 | It worked |
| 1 | It failed, for example the API refused the key |
| 2 | The command was typed wrong or not confirmed, and nothing was changed |

## Development

```bash
git clone https://github.com/artie-labs/artiecli.git
cd artiecli
go test ./...
go build ./cmd/artie
```

`internal/operations/operations.json` lists every API operation. Artie engineers update it from the API's OpenAPI spec:

```bash
go run ./internal/operations/generate < openapi.yaml > internal/operations/operations.json
```

## License

[MIT](LICENSE)
