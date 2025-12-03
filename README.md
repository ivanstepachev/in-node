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

The agent looks for `config.yaml` next to the binary by default. Override the location only when the file lives elsewhere: `./agent -config /path/to/config.yaml`.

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
  level: "error"
```

If `config.yaml` is missing the agent falls back to safe defaults (`server_id=local`, `backend_url=http://127.0.0.1:9000`, 5 s interval, the skip list above, and `logging.level=error`).

## Runtime behaviour

- Reads `/proc/stat`, `/proc/net/dev`, `/proc/softirqs`.
- Detects the public `server_ip` once via `https://api.ipify.org` and includes it in every payload.
- Posts JSON metrics to `<backend_url>/agent/metrics` every `interval_seconds` with a 3× retry (500 ms back-off). Metrics are rounded in-flight (CPU/softirq: 0.1%, bandwidth: 0.01 Mbps).
- Logs only error-level events (by default) via `stdout`/journald, with panic recovery and graceful shutdown on `SIGINT`/`SIGTERM`.

## Systemd install

Run the helper script as root to copy the binary, config, and set up the service:

```bash
sudo ./install.sh ./agent ./config.yaml
```

This installs the binary to `/usr/local/bin/in-agent`, the config to `/etc/in-agent/config.yaml`, writes `/etc/systemd/system/in-agent.service`, runs `systemctl daemon-reload`, and enables+starts the service. Rerun the script after upgrading the binary/config.