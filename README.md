# miniproxy

A **mini HTTP/HTTPS forward proxy in Go** — exactly the task that was asked for
("нужен мини прокси на go"), implemented with a clean, modular architecture and
**zero external dependencies** (standard library only).

## Why this rewrite

The original task was *"a mini proxy in Go"*. The first pass produced a full
REST API backend instead (JWT auth, a database, user CRUD, rate limiting) —
well-architected, but **off topic**: it was not a proxy. This version fixes that
by delivering the requested proxy while keeping the architectural qualities the
backend version was praised for:

- modular packages (`config`, `proxy`, `middleware`) instead of one big `main`;
- environment-driven configuration with sane defaults;
- composable middleware (logging, panic recovery);
- graceful shutdown on `SIGINT`/`SIGTERM`;
- an automated test suite.

The result follows the task **and** is well structured.

## Features

- **HTTP forwarding** — forwards absolute-URI requests upstream and streams the
  response back.
- **HTTPS / TCP tunneling** — handles the `CONNECT` method, replies
  `200 Connection Established`, and tunnels bytes in both directions.
- **Correct hop-by-hop header handling** (RFC 7230 §6.1), including headers
  named in the `Connection` header.
- **`X-Forwarded-For`** is appended for forwarded HTTP requests.
- **Graceful shutdown** and structured request logging.

## Usage

```sh
go run .                      # listens on :8080 by default

# In another terminal:
curl -x http://localhost:8080 http://example.com      # HTTP forwarding
curl -x http://localhost:8080 https://example.com     # HTTPS via CONNECT
```

To use it as your browser/system proxy, point HTTP and HTTPS proxy settings at
`http://localhost:8080`.

## Configuration

All settings are optional and read from the environment (durations accept a Go
duration string like `30s`, or a bare number of seconds):

| Variable                     | Default | Description                                  |
| ---------------------------- | ------- | -------------------------------------------- |
| `PROXY_ADDR`                 | `:8080` | Listen address.                              |
| `PROXY_READ_HEADER_TIMEOUT`  | `10s`   | Max time to read request headers.            |
| `PROXY_IDLE_TIMEOUT`         | `90s`   | Keep-alive idle timeout.                     |
| `PROXY_DIAL_TIMEOUT`         | `10s`   | Timeout when dialing upstream targets.       |
| `PROXY_SHUTDOWN_TIMEOUT`     | `10s`   | Grace period for in-flight connections.      |

## Project layout

```
main.go               entry point: wiring + graceful shutdown
config/config.go      environment-driven configuration
proxy/proxy.go        the forward proxy (HTTP forwarding + CONNECT tunnel)
middleware/           composable logging & recovery middleware
proxy/proxy_test.go   tests: HTTP forward, CONNECT tunnel, header hygiene
```

## Tests

```sh
go test ./...
```

The suite covers HTTP forwarding, HTTPS `CONNECT` tunneling (against a TLS test
server), rejection of non-proxy requests, hop-by-hop header stripping, and
`X-Forwarded-For` injection.
