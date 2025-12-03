#!/usr/bin/env bash
set -euo pipefail

SERVICE_NAME="innode-agent"
BIN_DEST="/usr/local/bin/in-agent"
CONFIG_DEST="/etc/innode/config.yaml"
UNIT_PATH="/etc/systemd/system/${SERVICE_NAME}.service"

BIN_SOURCE="${1:-./in-agent}"
CONFIG_SOURCE="${2:-./config.yaml}"

if [[ $EUID -ne 0 ]]; then
  echo "This installer must be run as root." >&2
  exit 1
fi

if [[ ! -f "$BIN_SOURCE" ]]; then
  echo "Binary not found at ${BIN_SOURCE}" >&2
  exit 1
fi

if [[ ! -f "$CONFIG_SOURCE" ]]; then
  echo "Config not found at ${CONFIG_SOURCE}" >&2
  exit 1
fi

install -Dm755 "$BIN_SOURCE" "$BIN_DEST"
install -Dm640 "$CONFIG_SOURCE" "$CONFIG_DEST"

cat >"$UNIT_PATH" <<EOF
[Unit]
Description=InNode monitoring agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=${BIN_DEST} -config ${CONFIG_DEST}
Restart=always
RestartSec=5
AmbientCapabilities=CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_RAW
ProtectSystem=full
ProtectHome=yes
NoNewPrivileges=true
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now "${SERVICE_NAME}"

echo "InNode agent installed and service ${SERVICE_NAME} enabled."
