# Artie CLI

A command-line interface for interacting with the Artie API.

## Installation

```bash
go install github.com/artie-labs/artiecli/cmd/artie@latest
```

## Usage

> The Artie CLI requires an API key to authenticate with the Artie API. If you don't have this, you can generate one from our dashboard.

```bash
artie auth login

# or, in a script
export ARTIE_API_KEY=your_api_key
```

### Commands

```bash
artie pipelines list
```

## Development

This project is written in Go. To build from source:

```bash
git clone https://github.com/artie-labs/artiecli.git
cd artiecli
go build ./cmd/artie
```

## License

[MIT](LICENSE) 
