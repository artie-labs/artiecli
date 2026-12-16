# Artie CLI

A command-line interface for interacting with the Artie API.

## Installation

You can install it via go install or download the binaries under [releases](https://https://github.com/artie-labs/artiecli/releases)

```bash
go install github.com/artie-labs/artiecli@latest
```

## Usage

> The Artie CLI requires an API key to authenticate with the Artie API. If you don't have this, you can generate one from our dashboard.

```bash
export ARTIE_API_KEY=your_api_key
```

### Commands

```bash
artiecli list-deployments

artiecli get-deployment --deployment-uuid UUID

artiecli cancel-deployment-backfill --deployment-uuid UUID --table-uuids UUID1,UUID2
```

### Export catalog lineage

Use the destination **connector** UUID, not a pipeline UUID. Start by inspecting
the OpenLineage events locally. Each line describes one source and destination
table pair in the last catalog sync, including known column mappings.

```sh
artiecli export-lineage --destination-uuid UUID > lineage.ndjson
```

To send events, choose one of these options:

- Set `OPENLINEAGE_API_KEY` for a receiver that needs a bearer token. Pass the full, trusted HTTPS endpoint with `--endpoint https://example.org/api/v1/lineage`.
- For [Snowflake Horizon](https://docs.snowflake.com/en/user-guide/external-lineage), set `SNOWFLAKE_TOKEN` to a programmatic access token with `INGEST LINEAGE` and access to the target objects. Use Enterprise Edition or higher. Confirm the account matches the connector before sending. The CLI cannot verify that association.

```sh
artiecli export-lineage --destination-uuid UUID --snowflake-account MYORG-MY_ACCOUNT
```

Run after a catalog sync to refresh the graph. Only visible Artie mappings are
exported. Missing mappings do not delete previously sent edges. If the command
fails, discard partial files and rerun. Receivers may see repeated events with
the same run ID for the same snapshot.

## Development

This project is written in Go. To build from source:

```bash
git clone https://github.com/artie-labs/artiecli.git
cd artiecli
go build
```

## License

[MIT](LICENSE) 
