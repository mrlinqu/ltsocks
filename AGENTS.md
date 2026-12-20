# ltsocks contributor guide

## Project purpose

`ltsocks` is a small Go SOCKS5 TCP proxy. It currently accepts the no-authentication method and implements `CONNECT`, with direct outbound connections or an optional SOCKS5 upstream.

## Layout

- `cmd/ltsocks` contains process setup, command-line flags, environment defaults, listener creation, and logging startup errors.
- `internal/socks5/server.go` contains server options, listener acceptance, request handling, dialing selection, and bidirectional forwarding.
- `internal/socks5/protocol.go` contains SOCKS5 handshake and client request/reply encoding.
- `internal/socks5/upstream.go` contains the SOCKS5 client exchange used to connect through an upstream proxy.
- `go.mod` declares the canonical module path: `github.com/mrlinqu/ltsocks`.

Keep command-line concerns out of `internal/socks5`. Keep wire-format parsing and encoding in `protocol.go`; upstream protocol handling belongs in `upstream.go`. Add dependencies only when the standard library does not provide a clear solution.

## Protocol and behavior

- Preserve correct SOCKS5 version, command, address-type, and reply handling.
- Read network protocol data with `io.ReadFull` or an equivalent length-checked method. Handle short writes instead of assuming one `Write` transmits the entire message.
- Close connections on every failed dial or negotiation path.
- Maintain half-close behavior while proxying so one direction can finish without prematurely discarding data in the other direction.
- This project currently has no authentication, UDP ASSOCIATE, or BIND support. Update the README and this guide when adding user-visible capabilities.

## Configuration

`-listen` / `LISTEN` configure the listener (default `0.0.0.0:1080`). `-upstream` / `UPSTREAM` configure an optional upstream SOCKS5 address (empty means direct dialing). Preserve these defaults unless a deliberate behavior change is documented.

## Development commands

Run these from the repository root:

```sh
gofmt -w ./cmd ./internal
go build ./cmd/ltsocks
go test ./...
```

When changing protocol behavior, add focused tests for parsing, replies, and upstream exchanges. Keep tests deterministic and avoid external network dependencies.
