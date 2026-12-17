#!/usr/bin/env bash
# Install or upgrade wichtelbot as a systemd service. Run as root from the
# unpacked package directory (see scripts/package.sh):
#
#   tar xzf wichtelbot-*.tar.gz && cd wichtelbot-*/ && sudo ./install.sh
#
# Installs to /opt/wichtelbot, runs as the system user `wichtelbot`.
# An existing .env and database are kept; the database is backed up to
# db/wichtel.db.bak before the service restarts on the new version.
# On first install .env is created from .env.dist and the service is not
# started: edit /opt/wichtelbot/.env, then `systemctl start wichtelbot`.
# Admin CLI afterwards: `wichtelctl help`.

set -euo pipefail

SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PREFIX="/opt/wichtelbot"
UNIT_DIR="/etc/systemd/system"
SERVICE_USER="wichtelbot"

if [[ $EUID -ne 0 ]]; then
	echo "run as root: sudo $0" >&2
	exit 1
fi

for f in wichtelbot templates static snippets.json .env.dist wichtelbot.service wichtelctl; do
	[[ -e "$SRC/$f" ]] || { echo "missing $f, run from the unpacked package" >&2; exit 1; }
done

echo "installing wichtelbot $(cat "$SRC/VERSION" 2>/dev/null || echo '?') to $PREFIX"

if ! id "$SERVICE_USER" &>/dev/null; then
	useradd --system --home-dir "$PREFIX" --no-create-home --shell /usr/sbin/nologin "$SERVICE_USER"
fi

first_install=false
[[ -f "$PREFIX/.env" ]] || first_install=true

if systemctl is-active --quiet wichtelbot; then
	systemctl stop wichtelbot
fi

install -d -m 0755 "$PREFIX"
install -d -m 0750 -o "$SERVICE_USER" -g "$SERVICE_USER" "$PREFIX/db"

if [[ -f "$PREFIX/db/wichtel.db" ]]; then
	cp -p "$PREFIX/db/wichtel.db" "$PREFIX/db/wichtel.db.bak"
fi

# app files are owned by root, the service can only read them
install -m 0755 "$SRC/wichtelbot" "$PREFIX/wichtelbot"
install -m 0644 "$SRC/snippets.json" "$SRC/.env.dist" "$PREFIX/"
rm -rf "$PREFIX/templates" "$PREFIX/static"
cp -R "$SRC/templates" "$SRC/static" "$PREFIX/"
chown -R root:root "$PREFIX/templates" "$PREFIX/static"
chmod -R u=rwX,go=rX "$PREFIX/templates" "$PREFIX/static"
[[ -f "$SRC/VERSION" ]] && install -m 0644 "$SRC/VERSION" "$PREFIX/VERSION"

if $first_install; then
	install -m 0640 -o root -g "$SERVICE_USER" "$SRC/.env.dist" "$PREFIX/.env"
fi

install -m 0755 "$SRC/wichtelctl" /usr/local/bin/wichtelctl
install -m 0644 "$SRC/wichtelbot.service" "$UNIT_DIR/wichtelbot.service"
systemctl daemon-reload
systemctl enable wichtelbot >/dev/null

if $first_install; then
	echo
	echo "first install: edit $PREFIX/.env (ports, https),"
	echo "then start with: systemctl start wichtelbot"
else
	systemctl restart wichtelbot
	echo "restarted, status: wichtelctl status / journalctl -u wichtelbot -f"
fi
