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

Options can also be set with `LISTEN`, `UPSTREAM`, and `LOG_LEVEL` environment variables. Command-line flags take precedence. The default listen address is `0.0.0.0:1080`; the default upstream is empty (direct dialing).

Logs are JSON objects written to stdout and include a timestamp and level. Set the minimum level with `-log-level` or `LOG_LEVEL`: `debug`, `info` (default), `warn`, or `error`. For example, `-log-level warn` emits warnings and errors.

At `info`, logs record server startup and successful target connections. `warn` records client handshake/request failures, unsupported commands, failed target connections, and proxy-copy errors. `debug` adds client addresses, parsed request details, selected dial mode, and byte counts and durations for each proxy direction. `error` is reserved for server-level failures such as listener startup or failure to send a success reply.

Build with `go build ./cmd/ltsocks`.

Each binary embeds a project ID, version, commit SHA, and UTC build date. The Docker workflow supplies the release/ref name, full commit SHA, and build timestamp. Run `ltsocks -version` to print the embedded values; they are also included in the structured startup log. Local `make build` derives version and commit from Git, and accepts overrides such as `make build VERSION=v1.2.3`.

## Docker

Build and run a local image:

```sh
make docker-build
make docker-run
```

The image is built in two stages and runs as an unprivileged user on `scratch`. It listens on TCP port `1080` for SOCKS5 and port `9090` for Prometheus metrics. The container image sets `METRICS_LISTEN=0.0.0.0:9090` so a Prometheus process in another container can scrape it; publish the metrics port only on trusted networks.

To build and push a multi-platform image manually, log in to `ghcr.io` first, then run `make docker-push TAG=latest`. The GitHub Actions workflow builds pull requests without publishing; pushes to branches and version tags (`vX.Y.Z`) publish `ghcr.io/mrlinqu/ltsocks`. The `latest` tag follows the repository's default branch.

## Prometheus metrics

The server exposes Prometheus text-format metrics at `http://127.0.0.1:9090/metrics` by default. Configure the HTTP listener with `-metrics-listen` or `METRICS_LISTEN`; set it to an empty string with `-metrics-listen ""` to disable the endpoint. Bind to a reachable interface (for example `0.0.0.0:9090`) when Prometheus runs on another host or container, and restrict access at the network layer.

Exported metrics are `ltsocks_connections_total`, `ltsocks_active_connections`, `ltsocks_handshakes_total`, `ltsocks_requests_total`, `ltsocks_bytes_transferred_total`, `ltsocks_connection_errors_total`, and `ltsocks_connection_duration_seconds`. They cover accepted and active connections, request outcomes by command, handshake results, transferred bytes by direction, connection failures by stage, and a histogram of connection lifetimes. The endpoint also includes standard Go runtime and process metrics. Application metric labels use fixed values and do not include client addresses or target hosts.

## Project layout

- `cmd/ltsocks`: executable setup and command-line options.
- `internal/socks5`: SOCKS5 server, protocol messages, upstream client, and traffic forwarding.
- `internal/metrics`: Prometheus metric collection and the `/metrics` HTTP handler.

The protocol package is internal to this module so its API can evolve with the server implementation.
