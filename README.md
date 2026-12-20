# ltsocks

`ltsocks` is a lightweight SOCKS5 TCP proxy. It supports the SOCKS5 no-authentication method and the `CONNECT` command, with either direct connections or forwarding through another SOCKS5 proxy.

## Run

```sh
go run ./cmd/ltsocks -listen 0.0.0.0:1080
```

To use an upstream proxy:

```sh
go run ./cmd/ltsocks -listen 0.0.0.0:1080 -upstream 127.0.0.1:9050
```

Options can also be set with `LISTEN` and `UPSTREAM` environment variables. Command-line flags take precedence. The default listen address is `0.0.0.0:1080`; the default upstream is empty (direct dialing).

Build with `go build ./cmd/ltsocks`.

## Project layout

- `cmd/ltsocks`: executable setup and command-line options.
- `internal/socks5`: SOCKS5 server, protocol messages, upstream client, and traffic forwarding.

The protocol package is internal to this module so its API can evolve with the server implementation.
