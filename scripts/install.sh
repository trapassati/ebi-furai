#!/bin/sh
# Installs or updates Ebi Furai as a systemd service, from the latest
# release on GitHub (Linux, amd64 or arm64). Run as root:
#
#   curl -fsSL https://raw.githubusercontent.com/trapassati/ebi-furai/main/scripts/install.sh | sudo sh
#
# An update keeps the previous program and a copy of the database until the
# new version answers; if it doesn't, both are put back.
#
# The installed program checks the signature of the new one (from 1.27.0 on).
# ALLOW_UNSIGNED=1 skips that, for who runs this by hand.
#
# Updates asked from the app run this same script, from the copy in
# /usr/local/lib/ebi-furai (ebi-furai-update.service, with --from-app).
#
# Data:      /var/lib/ebi-furai   (database and backups)
# Settings:  /etc/ebi-furai/ebi-furai.env
# Service:   systemctl status ebi-furai / journalctl -u ebi-furai
set -eu
REPO=trapassati/ebi-furai
VERSION=${VERSION:-latest}
BIN=/usr/local/bin/ebi-furai
LIB=/usr/local/lib/ebi-furai
UNITS=/etc/systemd/system
STATE=/var/lib/ebi-furai-update # the result for the app, and what is needed to go back

[ "$(id -u)" = 0 ] || { echo "Run as root (sudo)." >&2; exit 1; }
case "$(uname -m)" in
  x86_64 | amd64) ARCH=amd64 ;;
  aarch64 | arm64) ARCH=arm64 ;;
  *) echo "Unsupported CPU: $(uname -m). Use the Docker image." >&2; exit 1 ;;
esac
command -v systemctl >/dev/null || { echo "systemd is needed." >&2; exit 1; }

from_app=
if [ "${1:-}" = --from-app ]; then
  from_app=1
  # First of all: a request left there would start this again and again.
  rm -rf /run/ebi-furai/update-request
fi

install -d -m 0755 "$STATE"
if command -v flock >/dev/null; then
  exec 9>"$STATE/lock"
  flock -n 9 || { echo "Another update is running." >&2; exit 1; }
fi

# The version of a program; nothing for those before 1.25.0, which have no
# such command.
version_of() { "$1" version 2>/dev/null | grep -xE '[0-9]+\.[0-9]+\.[0-9]+[0-9A-Za-z.-]*' || true; }

old='' new='' step=download failed=1 changed='' had_unit=''
[ ! -x "$BIN" ] || old=$(version_of "$BIN")

# What the app shows: running, ok, failed (nothing changed) or rolledback.
result() {
  printf '{"status":"%s","step":"%s","version":"%s","from":"%s","at":%s}\n' \
    "$1" "$step" "$new" "$old" "$(date +%s)" >"$STATE/result.tmp"
  chmod 0644 "$STATE/result.tmp"
  mv -f "$STATE/result.tmp" "$STATE/result.json"
}

# as_service runs a command as the user of the service: root never follows
# paths in a folder that user can write to.
as_service() { runuser -u ebi-furai -- "$@"; }

# copy_db FROM TO: the database, with its write-ahead log if there is one.
copy_db() {
  for f in reader.db reader.db-wal reader.db-shm; do
    as_service rm -f "$2/$f" || return 1
    if as_service test -f "$1/$f"; then as_service cp -p "$1/$f" "$2/$f" || return 1; fi
  done
}

go_back() {
  echo "Going back to the previous version…" >&2
  systemctl stop ebi-furai || true
  if [ "$changed" = replaced ]; then
    { cp -p "$STATE/ebi-furai" "$BIN.new" && mv -f "$BIN.new" "$BIN"; } || return 1
    [ -z "$had_unit" ] || cp -p "$STATE/ebi-furai.service" "$UNITS/ebi-furai.service" || return 1
    copy_db "$STATE/db" "$data" || return 1
  fi
  systemctl daemon-reload
  systemctl reset-failed ebi-furai 2>/dev/null || true
  systemctl start ebi-furai
}

tmp=$(mktemp -d)
finish() {
  code=$?
  trap - EXIT
  trap '' INT TERM HUP
  set +e
  if [ -n "$failed" ]; then
    [ "$code" != 0 ] || code=1
    status=failed keep=
    if [ -n "$changed" ]; then
      if go_back; then
        [ "$changed" = stopped ] || status=rolledback
        echo "The update failed ($step): the previous version is running again." >&2
      else
        keep=1
        echo "The update failed ($step), and so did going back: the previous program and database are in $STATE." >&2
      fi
    fi
    result "$status"
    [ -n "$keep" ] || clean_state
  fi
  rm -rf "$tmp" "$BIN.new"
  exit "$code"
}
clean_state() { rm -rf "$STATE/db" "$STATE/ebi-furai" "$STATE/ebi-furai.service"; }
trap finish EXIT
trap 'exit 130' INT TERM HUP
result running

if [ -n "${BASE_URL:-}" ]; then # tests
  base=$BASE_URL
elif [ "$VERSION" = latest ]; then
  base="https://github.com/$REPO/releases/latest/download"
else
  base="https://github.com/$REPO/releases/download/$VERSION"
fi
file="ebi-furai_linux_$ARCH.tar.gz"
fetch() { if command -v curl >/dev/null; then curl -fsSL "$1" -o "$2"; else wget -qO "$2" "$1"; fi; }
echo "Downloading $file ($VERSION)…"
fetch "$base/$file" "$tmp/$file"
fetch "$base/checksums.txt" "$tmp/checksums.txt"

# The program already here knows the keys of the releases: whoever replaces
# the files on GitHub cannot replace that one. A first installation has
# nothing to check with, nor do the programs before 1.27.0.
step=signature
if [ -z "$from_app" ] && [ "${ALLOW_UNSIGNED:-}" = 1 ]; then
  echo "Signature not checked (ALLOW_UNSIGNED=1)."
elif [ -n "$from_app" ] || { [ -x "$BIN" ] && "$BIN" verify-release >/dev/null 2>&1; }; then
  fetch "$base/checksums.txt.sig" "$tmp/checksums.txt.sig" || { echo "This version is not signed: not installed." >&2; exit 1; }
  "$BIN" verify-release "$tmp/checksums.txt" "$tmp/checksums.txt.sig" || { echo "The signature is not valid: not installed." >&2; exit 1; }
  echo "Signature verified."
fi
step=checksum
(cd "$tmp" && grep " $file\$" checksums.txt | sha256sum -c -)
mkdir "$tmp/new"
tar -xzf "$tmp/$file" -C "$tmp/new" --no-same-owner
src=$tmp/new
install -m 0755 "$src/ebi-furai" "$BIN.new" # run from here: /tmp may not allow it
new=$(version_of "$BIN.new")

if [ -n "$from_app" ] && [ -n "$new" ] && [ "$new" = "$old" ]; then
  echo "Ebi Furai $new is already installed."
  failed=
  result ok
  exit 0
fi

# An old version is signed too, but may have known flaws.
if [ -n "$from_app" ] && [ -n "$old" ] && [ "$(printf '%s\n%s\n' "$old" "$new" | sort -V | tail -n 1)" != "$new" ]; then
  step=older
  echo "Ebi Furai $new is older than $old: not installed." >&2
  exit 1
fi

step=install
id ebi-furai >/dev/null 2>&1 || useradd --system --home-dir /var/lib/ebi-furai --shell /usr/sbin/nologin ebi-furai
install -d -m 0755 /etc/ebi-furai "$LIB" /usr/local/share/doc/ebi-furai
[ -f /etc/ebi-furai/ebi-furai.env ] || install -m 0640 -g ebi-furai "$src/.env.example" /etc/ebi-furai/ebi-furai.env
cp -r "$src/LICENSE" "$src/NOTICE" "$src/licenses" /usr/local/share/doc/ebi-furai/ 2>/dev/null || true

running=
if systemctl is-active --quiet ebi-furai; then
  running=1
  # The settings in use, wherever they come from.
  setting() { tr '\0' '\n' <"/proc/$(systemctl show -p MainPID --value ebi-furai)/environ" | sed -n "s/^$1=//p" | tail -n 1; }
  data=$(setting DATA_DIR)
  as_service test -f "$data/reader.db" || { echo "No database in \"$data\"." >&2; exit 1; }
  listen=$(setting LISTEN_ADDR)

  step=copy
  clean_state
  cp -p "$BIN" "$STATE/ebi-furai"
  if [ -f "$UNITS/ebi-furai.service" ]; then
    cp -p "$UNITS/ebi-furai.service" "$STATE/ebi-furai.service"
    had_unit=1
  fi
  install -d -m 0700 -o ebi-furai -g ebi-furai "$STATE/db"
  echo "Saving the database…"
  changed=stopped
  systemctl stop ebi-furai
  copy_db "$data" "$STATE/db"
  step=install
  changed=replaced
fi

mv -f "$BIN.new" "$BIN"
install -m 0644 "$src/ebi-furai.service" "$UNITS/ebi-furai.service"
systemctl daemon-reload

# healthy waits for the new version to answer. A large database can take
# minutes to be converted: only a program that stops is a failure before
# 15 minutes.
healthy() {
  good=0 waited=0
  while [ "$waited" -lt 900 ]; do
    sleep 1
    waited=$((waited + 1))
    [ "$(systemctl show -p NRestarts --value ebi-furai)" = 0 ] || return 1
    systemctl is-active --quiet ebi-furai || return 1
    if as_service env LISTEN_ADDR="$listen" "$BIN" healthcheck >/dev/null 2>&1; then
      good=$((good + 1))
      [ "$good" -lt 3 ] || return 0
    else
      good=0
    fi
  done
  return 1
}

if [ -n "$running" ]; then
  step=start
  systemctl reset-failed ebi-furai 2>/dev/null || true
  systemctl start ebi-furai
  echo "Waiting for the new version to answer…"
  healthy
fi
failed=

# Updates from the app: only once the new version is known to work. Who
# turned ebi-furai-update.path off finds it still off.
if [ -f "$src/ebi-furai-update.path" ]; then
  first=
  [ -f "$UNITS/ebi-furai-update.path" ] || first=1
  install -m 0755 "$src/install.sh" "$LIB/install.sh"
  install -m 0644 "$src/ebi-furai-update.service" "$src/ebi-furai-update.path" "$UNITS/"
  systemctl daemon-reload
  [ -z "$first" ] || systemctl enable --quiet --now ebi-furai-update.path
fi
result ok
clean_state

if [ -n "$running" ]; then
  echo "Ebi Furai${new:+ $new} updated and restarted."
else
  systemctl enable --now ebi-furai
  echo "Ebi Furai is running on port 9099."
  echo "Open http://$(hostname -I 2>/dev/null | awk '{print $1}'):9099 and use the setup code from:"
  echo "  journalctl -u ebi-furai | grep 'setup code'"
fi
