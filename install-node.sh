#!/usr/bin/env bash
set -euo pipefail

INSTALL_DIR="${PUFFER_NODE_DIR:-/opt/pufferpanel-node}"
NODE_IMAGE="${PUFFER_NODE_IMAGE:-ghcr.io/alex11e/pufferpanel:branch-v3}"
CONFIG_TARGET="$INSTALL_DIR/config/config.json"
COMPOSE="$INSTALL_DIR/docker-compose.yml"

if [[ "$(uname -s)" != Linux ]]; then
  echo "A külön Docker-node telepítő jelenleg csak Linuxon támogatott." >&2
  exit 1
fi

if [[ "$INSTALL_DIR" != /* || "$INSTALL_DIR" == *[[:space:]]* || "$INSTALL_DIR" == *'"'* ]]; then
  echo "A node telepítési útvonala legyen abszolút, és ne tartalmazzon szóközt vagy idézőjelet." >&2
  exit 1
fi

if [[ "$NODE_IMAGE" == *[[:space:]]* || "$NODE_IMAGE" == *'"'* ]]; then
  echo "Érvénytelen node image név: $NODE_IMAGE" >&2
  exit 1
fi

if [[ $EUID -eq 0 ]]; then
  SUDO=""
else
  if ! command -v sudo >/dev/null 2>&1; then
    echo "Futtasd rootként, vagy telepítsd a sudo csomagot." >&2
    exit 1
  fi
  SUDO="sudo"
fi

if ! command -v apt-get >/dev/null 2>&1; then
  echo "Ez a telepítő jelenleg Debian és Ubuntu rendszereket támogat." >&2
  exit 1
fi

if ! command -v docker >/dev/null 2>&1; then
  $SUDO apt-get update
  $SUDO apt-get install -y ca-certificates curl
  curl -fsSL https://get.docker.com | $SUDO sh
fi
if ! command -v python3 >/dev/null 2>&1; then
  $SUDO apt-get update
  $SUDO apt-get install -y python3
fi

if ! $SUDO docker compose version >/dev/null 2>&1; then
  echo "A Docker Compose v2 nem érhető el." >&2
  exit 1
fi

echo "Ez csak a node daemont telepíti; PufferPanel panelt és panel-checkoutot nem telepít."
echo "A node a host Docker socketjét használja, ami root jogosultságnak felel meg."
printf 'A panel Deploy oldaláról letöltött node-konfiguráció JSON-fájlja: ' >/dev/tty
read -r CONFIG_SOURCE </dev/tty

if [[ ! -f "$CONFIG_SOURCE" ]]; then
  echo "A node-konfiguráció nem található: $CONFIG_SOURCE" >&2
  exit 1
fi

if ! python3 - "$CONFIG_SOURCE" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as config_file:
    config = json.load(config_file)
if not isinstance(config, dict):
    raise SystemExit("A node-konfiguráció gyökéreleme nem JSON-objektum.")
panel = config.get("panel")
daemon = config.get("daemon")
if not isinstance(panel, dict) or panel.get("enable") is not False:
    raise SystemExit("A konfigurációban a panel.enable értékének false-nak kell lennie.")
if isinstance(daemon, dict) and daemon.get("enable") is False:
    raise SystemExit("A konfigurációban a daemon.enable nem lehet false.")
PY
then
  echo "Ellenőrizd a panel Deploy oldaláról kimásolt node-konfigurációt." >&2
  exit 1
fi

$SUDO mkdir -p "$INSTALL_DIR/config" "$INSTALL_DIR/data" "$INSTALL_DIR/logs"
if $SUDO test -f "$CONFIG_TARGET"; then
  if ! cmp -s "$CONFIG_SOURCE" "$CONFIG_TARGET"; then
    printf 'A meglévő node-konfiguráció lecserélése? [i/N] ' >/dev/tty
    read -r replace_config </dev/tty
    case "$replace_config" in
      [iI]|[iI][gG][eE][nN]|[yY]|[yY][eE][sS]) ;;
      *) echo "A meglévő konfiguráció megőrizve."; exit 1 ;;
    esac
  fi
else
  replace_config=yes
fi

if [[ "${replace_config:-no}" == yes ]]; then
  config_tmp=$(mktemp)
  trap 'rm -f -- "$config_tmp"' EXIT
  cp "$CONFIG_SOURCE" "$config_tmp"
  chmod 600 "$config_tmp"
  $SUDO install -m 600 "$config_tmp" "$CONFIG_TARGET"
  rm -f -- "$config_tmp"
  trap - EXIT
fi

compose_tmp=$(mktemp)
trap 'rm -f -- "$compose_tmp"' EXIT
cat >"$compose_tmp" <<COMPOSE
services:
  docker-node:
    image: "$NODE_IMAGE"
    restart: unless-stopped
    network_mode: host
    environment:
      PUFFER_PANEL_ENABLE: "false"
      PUFFER_PLATFORM: docker
      PUFFER_DOCKER_DISALLOWHOST: "true"
    entrypoint: ["/pufferpanel/bin/entrypoint.sh"]
    volumes:
      - type: bind
        source: "$CONFIG_TARGET"
        target: /etc/pufferpanel/config.json
        read_only: true
      - type: bind
        source: "$INSTALL_DIR/data"
        target: /var/lib/pufferpanel
      - type: bind
        source: "$INSTALL_DIR/logs"
        target: /var/log/pufferpanel
      - /var/run/docker.sock:/var/run/docker.sock
COMPOSE
$SUDO install -m 644 "$compose_tmp" "$COMPOSE"
rm -f -- "$compose_tmp"
trap - EXIT

echo "A node image letöltése: $NODE_IMAGE"
$SUDO docker pull "$NODE_IMAGE"
$SUDO docker compose --project-directory "$INSTALL_DIR" -f "$COMPOSE" up -d

echo "A külön node telepítése kész: $INSTALL_DIR"
echo "A node naplója: $SUDO docker compose --project-directory \"$INSTALL_DIR\" -f \"$COMPOSE\" logs -f"