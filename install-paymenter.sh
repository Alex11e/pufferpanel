#!/usr/bin/env bash
set -euo pipefail

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
HOME_DIR=/opt/pufferpanel-paymenter
ENV_FILE="$HOME_DIR/config.env"

if [[ $EUID -ne 0 ]]; then
  echo "Futtasd rendszergazdaként: sudo bash install-paymenter.sh" >&2
  exit 1
fi
for command in docker openssl flock; do
  if ! command -v "$command" >/dev/null 2>&1; then
    echo "Hiányzó függőség: $command" >&2
    exit 1
  fi
done
if ! docker compose version >/dev/null 2>&1; then
  echo "Docker Compose v2 szükséges." >&2
  exit 1
fi

umask 077
if [[ -L "$HOME_DIR" ]]; then
  echo "A Paymenter könyvtára nem lehet szimbolikus hivatkozás." >&2
  exit 1
fi
mkdir -p "$HOME_DIR"
chmod 700 "$HOME_DIR"
exec 9>"$HOME_DIR/install.lock"
if ! flock -n 9; then
  echo "A Paymenter telepítője már fut." >&2
  exit 1
fi
temp_file=
trap 'if [[ -n "$temp_file" ]]; then rm -f -- "$temp_file"; fi' EXIT
if [[ -d "$HOME_DIR/database" ]] && [[ -n "$(find "$HOME_DIR/database" -mindepth 1 -print -quit)" ]] && \
   { [[ ! -s "$ENV_FILE" ]] || [[ ! -s "$HOME_DIR/state/.env" ]]; }; then
  echo "A meglévő adatbázishoz hiányzik a config.env vagy az alkalmazáskulcs; állítsd helyre a biztonsági mentésből." >&2
  exit 1
fi
if [[ ! -f "$ENV_FILE" ]]; then
  db_password=$(openssl rand -hex 32)
  root_password=$(openssl rand -hex 32)
  temp_file=$(mktemp "$HOME_DIR/.config.env.XXXXXX")
  printf 'PAYMENTER_HOME=%s\nPAYMENTER_DB_PASSWORD=%s\nPAYMENTER_DB_ROOT_PASSWORD=%s\n' \
    "$HOME_DIR" "$db_password" "$root_password" > "$temp_file"
  mv -- "$temp_file" "$ENV_FILE"
  temp_file=
  unset db_password root_password
fi
mkdir -p "$HOME_DIR"/{database,state,logs,public,themes,extensions}
if [[ ! -f "$HOME_DIR/state/.env" ]]; then
  app_key=$(openssl rand -hex 16)
  temp_file=$(mktemp "$HOME_DIR/state/.env.XXXXXX")
  printf 'APP_KEY=%s\n' "$app_key" > "$temp_file"
  mv -- "$temp_file" "$HOME_DIR/state/.env"
  temp_file=
  unset app_key
fi
if [[ ! -s "$ENV_FILE" || ! -s "$HOME_DIR/state/.env" ]]; then
  echo "A Paymenter konfigurációja üres; állítsd helyre biztonsági mentésből." >&2
  exit 1
fi
if ! grep -Eq '^APP_KEY=.+$' "$HOME_DIR/state/.env"; then
  echo "Az alkalmazáskulcs hiányzik; állítsd helyre a biztonsági mentésből." >&2
  exit 1
fi
if ! grep -Fxq "PAYMENTER_HOME=$HOME_DIR" "$ENV_FILE" || \
   ! grep -Eq '^PAYMENTER_DB_PASSWORD=.+$' "$ENV_FILE" || \
   ! grep -Eq '^PAYMENTER_DB_ROOT_PASSWORD=.+$' "$ENV_FILE"; then
  echo "A Paymenter adatbázis-konfigurációja hiányos; állítsd helyre a biztonsági mentésből." >&2
  exit 1
fi
chmod 600 "$ENV_FILE"
# PHP runs as nginx inside the container; the parent directory remains root-only on the host.
chmod 755 "$HOME_DIR/state"
chmod 644 "$HOME_DIR/state/.env"

install -d -m 755 "$HOME_DIR/extensions/Servers/PufferPanel"
install -m 644 "$ROOT/deploy/paymenter/PufferPanel/PufferPanel.php" \
  "$HOME_DIR/extensions/Servers/PufferPanel/PufferPanel.php"

docker compose --project-name pufferpanel-paymenter --env-file "$ENV_FILE" \
  -f "$ROOT/deploy/paymenter-compose.yml" up -d

echo "A konténerek indítása megtörtént; ez nem igazolja, hogy a Paymenter már készen áll."
echo "Az első beállítást a Paymenter menüben leírt parancsokkal végezd el."
echo "A Paymenter helyi címe: http://127.0.0.1:8081"
