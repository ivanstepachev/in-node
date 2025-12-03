# InNode Agent

Lightweight Go agent that collects node-level CPU idle time, bandwidth usage, and softirq load, then periodically sends the metrics to the Xray backend. Designed to stay under 20 MB RSS and below 1 % CPU on a single core.

## Building

```bash
go build -o agent ./cmd/agent
```

For static cross-builds (example for arm64):

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o agent-arm64 ./cmd/agent
```

## Configuration

The agent looks for `agent.yml` next to the binary by default. Override the location with `./agent -config /path/to/agent.yml`.

```yaml
server_id: "460"
backend_url: "https://backend.domain.com"
interval_seconds: 5

network:
  collect_bandwidth: true
  skip_interfaces:
    - "lo"
    - "docker"
    - "veth"
    - "br-"
    - "virbr"
    - "tap"
    - "tun"
    - "wg"
    - "zt"

logging:
  level: "info"
```

If `agent.yml` is missing the agent falls back to safe defaults (`server_id=local`, `backend_url=http://127.0.0.1:9000`, 5 s interval, and the skip list above).

## Runtime behaviour

- Reads `/proc/stat`, `/proc/net/dev`, `/proc/softirqs`.
- Posts JSON metrics to `<backend_url>/agent/metrics` every `interval_seconds` with a 3× retry (500 ms back-off).
- Logs in plain text via `stdout`, with panic recovery and graceful shutdown on `SIGINT`/`SIGTERM`.