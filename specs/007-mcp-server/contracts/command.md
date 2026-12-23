# Contract: the command

## `penny mcp`

Started by an assistant, not by a person. Takes no arguments; with any, it prints the usage and exits with 2, like other wrong commands.

| | |
| --- | --- |
| Settings | `PENNY_URL`, `PENNY_API_KEY`; see [data-model.md](../data-model.md) |
| Standard input | MCP messages, one per line |
| Standard output | MCP messages, one per line, and nothing else |
| Standard error | Why it did not start. Nothing during normal use, also not from Go's own log |
| Exit code 0 | The input ended, or the process was asked to stop |
| Exit code 1 | A setting is missing or malformed, or the input was not MCP |

It names itself `penny` to the assistant. It never needs or reads the server's settings.

Startup messages, one line for each wrong setting:

- `PENNY_URL is required, for example https://links.example.com`
- `PENNY_URL must be the https address of your Penny without a path, for example https://links.example.com`
- `PENNY_URL must start with https://, because the API key could be read on the way. Only a Penny on this computer may use http://`
- `PENNY_API_KEY is required. Create a key in Penny under "Settings"`
- `PENNY_API_KEY is not a complete Penny key. It is "penny_" and 32 more characters`

The usage gets the line `penny mcp` with "connect an AI assistant (started by the assistant)".

## Building

From a copy of the repository, with Docker, for example for Windows:

```sh
docker run --rm -v "$PWD:/src" -w /src -e CGO_ENABLED=0 -e GOOS=windows -e GOARCH=amd64 golang:1.27 \
  go build -buildvcs=false -trimpath -o bin/penny.exe ./cmd/penny
```

| System | `GOOS` | `GOARCH` | File |
| --- | --- | --- | --- |
| Windows | `windows` | `amd64`, or `arm64` | `bin/penny.exe` |
| macOS | `darwin` | `arm64`, or `amd64` for Intel | `bin/penny` |
| Linux | `linux` | `amd64`, or `arm64` | `bin/penny` |

The README has a complete command for each system, on one line, in the form that the system's usual shell understands.

## Entry in an assistant

Many assistants read this form. The README says where Claude Desktop keeps it, and gives the command that adds it to Claude Code.

```json
{
  "mcpServers": {
    "penny": {
      "command": "/full/path/to/penny",
      "args": ["mcp"],
      "env": {
        "PENNY_URL": "https://links.example.com",
        "PENNY_API_KEY": "your key"
      }
    }
  }
}
```
