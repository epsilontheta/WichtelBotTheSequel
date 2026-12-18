#!/usr/bin/env bash
# Local test environment for Wichtelbot.
#
# Runs the dev server from .testenv/ with its own throwaway database, so the
# real db/ is never touched. Templates, static files and snippets are symlinked
# from the working copy: template edits show up on reload, Go changes need
# `restart`. A fresh database is seeded with a fake party.
#
# Usage: scripts/testenv.sh {start|stop|restart|reset|status|seed|logs}

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_DIR="$ROOT/.testenv"
BIN="$ENV_DIR/wichtelbot"
PID_FILE="$ENV_DIR/server.pid"
LOG_FILE="$ENV_DIR/server.log"
DB_FILE="$ENV_DIR/db/wichtel.db"
LINK_FILE="$ENV_DIR/link.txt"

# `wichtelbot dev` always listens on :3000
PORT=3000
URL="http://localhost:$PORT"
PASSWORD="test"
MODERATOR="Anna"
MEMBERS=("Ben" "Clara" "David" "Emma" "Felix" "Greta" "Hannes")

is_running() {
	[[ -f "$PID_FILE" ]] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null
}

port_in_use() {
	(echo >"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null
}

setup_dir() {
	mkdir -p "$ENV_DIR/db"
	ln -sfn "$ROOT/templates" "$ENV_DIR/templates"
	ln -sfn "$ROOT/static" "$ENV_DIR/static"
	ln -sfn "$ROOT/snippets.json" "$ENV_DIR/snippets.json"
	if [[ ! -f "$ENV_DIR/.env" ]]; then
		# plain http on localhost: the session cookie must not be Secure
		printf 'SECURE_COOKIES=false\n' >"$ENV_DIR/.env"
	fi
}

build() {
	echo "building $(git -C "$ROOT" rev-parse --abbrev-ref HEAD) ..."
	(cd "$ROOT" && go build -o "$BIN" .)
}

wait_for_server() {
	for _ in $(seq 1 50); do
		curl -fs -o /dev/null "$URL/" && return 0
		sleep 0.1
	done
	echo "server did not come up, see $LOG_FILE" >&2
	return 1
}

# register a user through the real API, prints the session cookie value
register() {
	local name="$1" key="${2:-}"
	curl -fs -o /dev/null -D - "$URL/register" \
		--data-urlencode "Username=$name" \
		--data-urlencode "Password=$PASSWORD" \
		--data-urlencode "Retry=$PASSWORD" \
		--data-urlencode "RoomKey=$key" |
		sed -n 's/^[Ss]et-[Cc]ookie: user=\([^;]*\).*/\1/p'
}

seed() {
	is_running || { echo "not running" >&2; exit 1; }
	local cookie link key
	cookie="$(register "$MODERATOR")"
	# the first party link the app shows its members
	link="$(curl -fsL -H "Cookie: user=$cookie" "$URL/profile" |
		sed -n 's#.*href="\(/\(join\|party\)/[A-Za-z0-9]*\)".*#\1#p' | head -n1)"
	key="${link##*/}"
	[[ -n "$key" ]] || { echo "seeding failed: no party key" >&2; exit 1; }
	for name in "${MEMBERS[@]}"; do
		register "$name" "$key" >/dev/null
	done
	echo "$link" >"$LINK_FILE"
	echo "seeded party $key: $MODERATOR (moderator), ${MEMBERS[*]}"
}

info() {
	echo "running at $URL (pid $(cat "$PID_FILE"))"
	if [[ -f "$LINK_FILE" ]]; then
		echo "link:     $URL$(cat "$LINK_FILE")"
		echo "users:    $MODERATOR (moderator), ${MEMBERS[*]}"
		echo "password: $PASSWORD"
	fi
}

start() {
	if is_running; then
		info
		return
	fi
	if port_in_use; then
		echo "port $PORT is already in use by another process" >&2
		exit 1
	fi
	setup_dir
	build
	local fresh=false
	if [[ ! -f "$DB_FILE" ]]; then
		(cd "$ENV_DIR" && "$BIN" init)
		rm -f "$LINK_FILE"
		fresh=true
	fi
	rm -f "$PID_FILE"
	# detach into its own session; the pid is written right before exec, so it
	# is the server's pid even if setsid forks. Redirect the whole background
	# subshell, or it keeps the caller's stdout open.
	(cd "$ENV_DIR" && exec setsid bash -c 'echo $$ >"$1"; exec "$2" dev' _ "$PID_FILE" "$BIN") \
		>"$LOG_FILE" 2>&1 </dev/null &
	for _ in $(seq 1 20); do
		[[ -s "$PID_FILE" ]] && break
		sleep 0.1
	done
	wait_for_server
	if $fresh; then
		seed
	fi
	info
}

stop() {
	if is_running; then
		local pid
		pid="$(cat "$PID_FILE")"
		kill "$pid"
		# wait until the port is free, so a following start does not collide
		for _ in $(seq 1 50); do
			kill -0 "$pid" 2>/dev/null || break
			sleep 0.1
		done
		echo "stopped"
	else
		echo "not running"
	fi
	rm -f "$PID_FILE"
}

case "${1:-}" in
start) start ;;
stop) stop ;;
restart) stop && start ;;
reset) stop && rm -f "$DB_FILE" "$LINK_FILE" && start ;;
status) if is_running; then info; else echo "not running"; fi ;;
seed) seed ;;
logs) tail -f "$LOG_FILE" ;;
*)
	echo "usage: $0 {start|stop|restart|reset|status|seed|logs}" >&2
	echo "  start    build and start (seeds a fake party on a fresh database)" >&2
	echo "  stop     stop the server" >&2
	echo "  restart  rebuild and restart, keeping the database" >&2
	echo "  reset    stop, wipe the database, start with a fresh seeded party" >&2
	echo "  status   show url and login data" >&2
	echo "  seed     add another fake party" >&2
	echo "  logs     follow the server log" >&2
	exit 1
	;;
esac
