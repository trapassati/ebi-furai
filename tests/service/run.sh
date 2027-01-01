#!/usr/bin/env bash
# Tests scripts/install.sh and the updates asked from the app on a real
# systemd, as root. It installs Ebi Furai on this machine and overwrites what
# is there: only for a throwaway machine (the CI, a container).
#
#   sudo I_KNOW=1 tests/service/run.sh BINARY-1.1.0 BINARY-1.2.0 KEY
#
# The binaries are builds of this code with those versions
# (-ldflags "-X main.version=1.1.0") that trust KEY: its public half is in
# internal/update/release-keys.txt when they are built.
set -euo pipefail
[[ "${I_KNOW:-}" == 1 ]] || { echo "This overwrites the installation on this machine: set I_KNOW=1."; exit 1; }
root="$(cd "$(dirname "$0")/../.." && pwd)"
bin1=$(realpath "$1") bin2=$(realpath "$2") key=$(realpath "$3")
work=$(mktemp -d)
chmod 755 "$work"
case "$(uname -m)" in x86_64) arch=amd64 ;; *) arch=arm64 ;; esac
file="ebi-furai_linux_$arch.tar.gz"
app=http://127.0.0.1:9099
result=/var/lib/ebi-furai-update/result.json

sign() { # KEY
  rm -f "$work/www/checksums.txt.sig"
  ssh-keygen -q -Y sign -f "$1" -n ebi-furai-release "$work/www/checksums.txt"
}
# release VERSION BINARY publishes a release on the local web server.
release() {
  rm -rf "$work/pkg"; mkdir -p "$work/pkg/licenses" "$work/www"
  cp "$2" "$work/pkg/ebi-furai"
  (cd "$root" && cp LICENSE NOTICE README.md CHANGELOG.md .env.example packaging/* scripts/install.sh "$work/pkg/")
  tar -C "$work/pkg" -czf "$work/www/$file" .
  (cd "$work/www" && sha256sum "$file" >checksums.txt)
  sign "$key"
  echo "{\"tag_name\":\"v$1\",\"body\":\"- News\"}" >"$work/www/latest.json"
}
fail() { echo "FAILED: $*"; journalctl -u ebi-furai -u ebi-furai-update --no-pager -n 60; cat "$result" 2>/dev/null; exit 1; }
ok() { echo "  ok: $*"; }
wait_result() { # STATUS
  for _ in $(seq 60); do
    if grep -q "\"status\":\"$1\"" "$result" 2>/dev/null && [[ ! -e /run/ebi-furai/update-request ]] &&
      ! systemctl is-active --quiet ebi-furai-update && [[ "$(systemctl show -p ActiveState --value ebi-furai-update)" != activating ]]; then return; fi
    sleep 0.5
  done
  fail "no result \"$1\""
}
healthy() { curl -sf --retry 20 --retry-delay 1 --retry-all-errors "$app/healthz" >/dev/null || fail "the app does not answer"; }
login() {
  curl -sf -c "$work/jar" -H 'Content-Type: application/json' -d '{"username":"admin","password":"service-test-123"}' "$app/api/login" >"$work/login" || fail "sign-in"
  csrf=$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d.get("csrf_token") or d.get("csrf"))' "$work/login")
}
api() { curl -sf -b "$work/jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' -X "$1" "$app$2" "${@:3}"; }
folder() { python3 -c 'import sqlite3; print([r[0] for r in sqlite3.connect("file:/var/lib/ebi-furai/reader.db?mode=ro", uri=True).execute("SELECT name FROM folders")])'; }

release 1.1.0 "$bin1"
(cd "$work/www" && exec python3 -m http.server 9098 --bind 127.0.0.1 >/dev/null 2>&1) &
trap 'kill %1 2>/dev/null; rm -rf "$work"' EXIT
sleep 1
export BASE_URL=http://127.0.0.1:9098
mkdir -p /etc/systemd/system/ebi-furai-update.service.d /etc/ebi-furai
printf '[Service]\nEnvironment=BASE_URL=%s\n' "$BASE_URL" >/etc/systemd/system/ebi-furai-update.service.d/test.conf
printf 'ADMIN_USER=admin\nADMIN_PASSWORD=service-test-123\nCOOKIE_SECURE=false\nUPDATE_CHECK_URL=%s/latest.json\n' "$BASE_URL" >/etc/ebi-furai/ebi-furai.env

echo "- first installation"
sh <"$root/scripts/install.sh"
healthy
[[ "$(ebi-furai version)" == 1.1.0 ]] || fail version
systemctl is-active --quiet ebi-furai-update.path || fail "the updater is not waiting for requests"
ok "installed, and ready for updates from the app"

echo "- update asked from the app"
release 1.2.0 "$bin2"
login
api POST /api/folders -d '{"name":"Kept"}' >/dev/null || fail folder
api GET /api/admin/update | grep -q '"available":true' || fail "no new version"
api GET /api/admin/update | grep -q '"self":' || fail "no update from the app"
api POST /api/admin/update/install >/dev/null || fail install
wait_result ok
healthy
[[ "$(ebi-furai version)" == 1.2.0 ]] || fail version
api GET /api/admin/update | grep -q '"current":"1.2.0"' || fail "the old version still runs"
[[ "$(folder)" == "['Kept']" ]] || fail "data lost: $(folder)"
[[ "$(ls /var/lib/ebi-furai-update)" == $'lock\nresult.json' ]] || fail "leftovers: $(ls /var/lib/ebi-furai-update)"
ok "the new version runs, with the same data"
if api POST /api/admin/update/install >/dev/null; then fail "an update was asked with no new version"; fi

echo "- a version that breaks the database and stops"
cat >"$work/broken" <<'X'
#!/bin/sh
case "$1" in
  version) echo 1.3.0 ;;
  serve) echo broken >"$DATA_DIR/reader.db"; rm -f "$DATA_DIR"/reader.db-*; exit 1 ;;
  *) exit 1 ;;
esac
X
release 1.3.0 "$work/broken"
sleep 1
runuser -u ebi-furai -- touch /run/ebi-furai/update-request
wait_result rolledback
healthy
grep -q '"version":"1.3.0","from":"1.2.0"' "$result" || fail result
[[ "$(ebi-furai version)" == 1.2.0 && "$(folder)" == "['Kept']" ]] || fail "not back as it was"
api GET /api/admin/update | grep -q '"status":"rolledback"' || fail "the app does not know"
ok "the previous version and its database are back"

echo "- a damaged download"
echo x >>"$work/www/$file"
pid=$(systemctl show -p MainPID --value ebi-furai)
runuser -u ebi-furai -- touch /run/ebi-furai/update-request
wait_result failed
grep -q '"step":"checksum"' "$result" || fail result
[[ "$(systemctl show -p MainPID --value ebi-furai)" == "$pid" ]] || fail "restarted for nothing"
ok "refused, without touching the server"

refused() { # STEP WHAT
  pid=$(systemctl show -p MainPID --value ebi-furai)
  rm -f "$result"
  sleep 1
  runuser -u ebi-furai -- touch /run/ebi-furai/update-request
  wait_result failed
  grep -q "\"step\":\"$1\"" "$result" || fail "$2: wrong step"
  [[ "$(systemctl show -p MainPID --value ebi-furai)" == "$pid" && "$(ebi-furai version)" == 1.2.0 ]] || fail "$2: installed"
  ok "$2: refused"
}
echo "- signatures"
release 1.3.0 "$work/broken"
ssh-keygen -q -t ed25519 -N "" -f "$work/other-key"
sign "$work/other-key"
refused signature "signed with another key"
if sh <"$root/scripts/install.sh"; then fail "another key, by hand: installed"; fi
ok "signed with another key, by hand: refused"
rm "$work/www/checksums.txt.sig"
refused signature "not signed"
release 1.3.0 "$work/broken"
echo >>"$work/www/checksums.txt"
refused signature "changed after the signature"
release 1.1.0 "$bin1"
refused older "an older version, signed"

echo "- update by hand, with updates from the app turned off"
systemctl disable --quiet --now ebi-furai-update.path
release 1.1.0 "$bin1"
sh <"$root/scripts/install.sh"
healthy
[[ "$(ebi-furai version)" == 1.1.0 && "$(folder)" == "['Kept']" ]] || fail version
if systemctl is-active --quiet ebi-furai-update.path; then fail "turned on again"; fi
ok "installed, and still off"
echo "all passed"
