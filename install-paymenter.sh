#!/usr/bin/env bash
set -euo pipefail

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
HOME_DIR=/opt/pufferpanel-paymenter
ENV_FILE="$HOME_DIR/config.env"
COMPOSE_FILE="$ROOT/deploy/paymenter-compose.yml"
action=${1:---install}

if [[ $# -gt 1 ]] || [[ "$action" != "--install" && "$action" != "--update" && "$action" != "--remove" && "$action" != "--network" && "$action" != "--menu" ]]; then
  echo "Használat: sudo bash install-paymenter.sh [--install|--update|--remove|--network|--menu]" >&2
  exit 1
fi

if [[ $EUID -ne 0 ]]; then
  echo "Futtasd rendszergazdaként: sudo bash install-paymenter.sh" >&2
  exit 1
fi
if [[ "$(uname -s)" != Linux ]]; then
  echo "A Paymenter telepítője jelenleg csak Linuxon támogatott." >&2
  exit 1
fi

ask_yes_no() {
  local answer
  printf '%s [i/N]: ' "$1" >/dev/tty
  read -r answer </dev/tty || return 1
  case "$answer" in [iI]|[iI][gG][eE][nN]|[yY]|[yY][eE][sS]) return 0 ;; *) return 1 ;; esac
}

if [[ "$action" == "--menu" ]]; then
  if [[ -e "$HOME_DIR/config.env" || -d "$HOME_DIR/database" ]]; then
    echo "Meglévő Paymenter-adatok találhatók: $HOME_DIR"
    if ask_yes_no "Beállítod a Paymenter helyi hálózati elérését?"; then
      action=--network
    elif ask_yes_no "Frissíted a Paymentert a telepítőben megadott verzióra? Előbb készíts mentést az adatbázisról, az APP_KEY-ről és az app kötetről."; then
      action=--update
    elif ask_yes_no "Eltávolítod a Paymenter konténereit? Az adatokat és köteteket megőrizzük."; then
      action=--remove
    else
      echo "A Paymenter változatlan maradt."
      exit 0
    fi
  elif ask_yes_no "Telepíted a Paymentert?"; then
    action=--install
  else
    echo "A Paymenter telepítése kimaradt."
    exit 0
  fi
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
if [[ "$action" != "--install" && ! -d "$HOME_DIR" ]]; then
  echo "Nem található Paymenter-telepítés: $HOME_DIR" >&2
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
unset PAYMENTER_APP_VOLUME PAYMENTER_BIND_IP
if [[ "$action" == "--remove" ]]; then
  if [[ ! -s "$ENV_FILE" ]]; then
    echo "Hiányzik a Paymenter konfigurációja; a konténerek eltávolítása megszakadt." >&2
    exit 1
  fi
  docker compose --project-name pufferpanel-paymenter --env-file "$ENV_FILE" \
    -f "$COMPOSE_FILE" down --remove-orphans
  echo "A Paymenter konténerei eltávolítva. Az adatbázis, beállítások és Docker-kötetek megmaradtak."
  exit 0
fi
if [[ "$action" == "--update" && ( ! -s "$ENV_FILE" || ! -s "$HOME_DIR/state/.env" ) ]]; then
  echo "A frissítéshez meglévő konfiguráció és alkalmazáskulcs szükséges." >&2
  exit 1
fi
if [[ "$action" == "--network" && ( ! -s "$ENV_FILE" || ! -s "$HOME_DIR/state/.env" ) ]]; then
  echo "Az elérés beállításához meglévő Paymenter-telepítés szükséges." >&2
  exit 1
fi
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

if [[ "$action" == "--network" ]]; then
  if ! command -v ip >/dev/null 2>&1; then
    echo "A hálózati címek listázásához az iproute2 ip parancsa szükséges." >&2
    exit 1
  fi
  if ! addresses=$(ip -o -4 addr show scope global); then
    echo "Nem sikerült lekérni a hálózati címeket." >&2
    exit 1
  fi
  ips=("127.0.0.1")
  while read -r index interface family address remainder; do
    address=${address%%/*}
    if [[ "$address" =~ ^10\.([0-9]{1,3}\.){2}[0-9]{1,3}$ ||
          "$address" =~ ^192\.168\.[0-9]{1,3}\.[0-9]{1,3}$ ||
          "$address" =~ ^172\.(1[6-9]|2[0-9]|3[01])\.[0-9]{1,3}\.[0-9]{1,3}$ ]]; then
      ips+=("$address")
    fi
  done <<< "$addresses"
  echo "1) 127.0.0.1 - csak ezen a gépen"
  for ((i=1; i<${#ips[@]}; i++)); do
    echo "$((i+1))) ${ips[i]} - helyi hálózat"
  done
  printf 'Válassz címet (0: megszakítás): ' >/dev/tty
  read -r choice </dev/tty
  if [[ "$choice" == "0" ]]; then
    echo "A Paymenter elérése nem változott."
    exit 0
  fi
  if [[ ! "$choice" =~ ^[1-9][0-9]*$ ]] || (( ${#choice} > 3 )) || (( choice > ${#ips[@]} )); then
    echo "Érvénytelen választás." >&2
    exit 1
  fi
  bind_ip=${ips[choice-1]}
  if [[ "$bind_ip" != "127.0.0.1" ]]; then
    echo "Figyelem: a HTTP-kapcsolat titkosítatlan; a tűzfalon csak megbízható eszközöknek engedélyezd a 8081-es portot."
    if ! ask_yes_no "Engedélyezed a Paymentert ezen a címen: $bind_ip:8081?"; then
      echo "A Paymenter elérése nem változott."
      exit 0
    fi
  fi
  temp_file=$(mktemp "$HOME_DIR/.config.env.XXXXXX")
  grep -v '^PAYMENTER_BIND_IP=' "$ENV_FILE" > "$temp_file"
  printf 'PAYMENTER_BIND_IP=%s\n' "$bind_ip" >> "$temp_file"
  mv -- "$temp_file" "$ENV_FILE"
  temp_file=
  if ! docker compose --project-name pufferpanel-paymenter --env-file "$ENV_FILE" \
    -f "$COMPOSE_FILE" up -d --no-recreate database cache; then
    echo "Az elérés mentve, de az adatbázis vagy a Redis nem indult el." >&2
    exit 1
  fi
  if ! docker compose --project-name pufferpanel-paymenter --env-file "$ENV_FILE" \
    -f "$COMPOSE_FILE" up -d --no-deps --force-recreate paymenter; then
    echo "Az elérés mentve, de a konténer újraindítása sikertelen. Ellenőrizd a Docker naplóját és a 8081-es portot." >&2
    exit 1
  fi
  echo "A beállított cím: http://$bind_ip:8081"
  echo "A konténer indítása nem garantálja az alkalmazás készenlétét; hiba esetén ellenőrizd a Paymenter naplóját."
  exit 0
fi

install -d -m 755 "$HOME_DIR/extensions/Servers/PufferPanel"
install -m 644 "$ROOT/deploy/paymenter/PufferPanel/PufferPanel.php" \
  "$HOME_DIR/extensions/Servers/PufferPanel/PufferPanel.php"

if [[ "$action" == "--update" ]]; then
  docker compose --project-name pufferpanel-paymenter --env-file "$ENV_FILE" \
    -f "$COMPOSE_FILE" pull
  old_volume=$(sed -n 's/^PAYMENTER_APP_VOLUME=//p' "$ENV_FILE" | tail -n 1)
  old_volume=${old_volume:-pufferpanel-paymenter_app}
  new_volume="pufferpanel-paymenter-app-$(openssl rand -hex 12)"
  docker volume create "$new_volume" >/dev/null
  temp_file=$(mktemp "$HOME_DIR/.config.env.XXXXXX")
  grep -v -e '^PAYMENTER_APP_VOLUME=' -e '^PAYMENTER_PREVIOUS_APP_VOLUME=' "$ENV_FILE" > "$temp_file"
  printf 'PAYMENTER_APP_VOLUME=%s\n' "$new_volume" >> "$temp_file"
  printf 'PAYMENTER_PREVIOUS_APP_VOLUME=%s\n' "$old_volume" >> "$temp_file"
  mv -- "$temp_file" "$ENV_FILE"
  temp_file=
  echo "Új alkalmazáskötet: $new_volume. Korábbi kötet: $old_volume (megőrizve)."
fi

if ! docker compose --project-name pufferpanel-paymenter --env-file "$ENV_FILE" \
  -f "$COMPOSE_FILE" up -d --force-recreate; then
  echo "A Paymenter indítása sikertelen. Ellenőrizd a Docker naplóját; a korábbi adatok és kötetek megmaradtak." >&2
  exit 1
fi

echo "A konténerek indítása megtörtént; ez nem igazolja, hogy a Paymenter már készen áll."
if [[ "$action" == "--update" ]]; then
  echo "Ellenőrizd a Paymenter naplóját, az adatbázis-migrációt és a témák/bővítmények kompatibilitását."
else
  echo "Első telepítéskor végezd el a Paymenter menüben leírt kezdeti beállítást."
fi
echo "A Paymenter helyi címe: http://127.0.0.1:8081"
echo "Helyi hálózati eléréshez futtasd: sudo bash \"$ROOT/install-paymenter.sh\" --network"
