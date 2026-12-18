#!/usr/bin/env bash
# Build and run wichtelbot as a container (docker or podman).
#
# Configuration and data live in DATA_DIR (default: the repo root):
#   DATA_DIR/.env   settings, created from .env.dist if missing
#   DATA_DIR/db/    sqlite database
#
# Usage: scripts/docker.sh {build|start|stop|restart|logs|status|admin ...|save|load FILE}
#
# Env: CONTAINER_ENGINE  docker or podman (default: whichever is installed)
#      DATA_DIR          see above
#      PUBLISH_ADDR      host address to publish on (default 0.0.0.0,
#                        use 127.0.0.1 behind a reverse proxy on the same host)
#      IMAGE, NAME       image and container name (default wichtelbot)

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DATA_DIR="$(realpath -m "${DATA_DIR:-$ROOT}")"
IMAGE="${IMAGE:-wichtelbot}"
NAME="${NAME:-wichtelbot}"
PUBLISH_ADDR="${PUBLISH_ADDR:-0.0.0.0}"
APP_DIR="/usr/src/wichtelbot"

if [[ -n "${CONTAINER_ENGINE:-}" ]]; then
	ENGINE="$CONTAINER_ENGINE"
elif command -v docker >/dev/null; then
	ENGINE=docker
elif command -v podman >/dev/null; then
	ENGINE=podman
else
	echo "neither docker nor podman found" >&2
	exit 1
fi

version() {
	git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo latest
}

# HTTP_PORT from the .env file, as the app sees it
http_port() {
	local port
	port="$(sed -n 's/^HTTP_PORT=\([0-9]*\).*/\1/p' "$DATA_DIR/.env" | tail -n1)"
	echo "${port:-8000}"
}

prepare_data() {
	mkdir -p "$DATA_DIR/db"
	if [[ ! -f "$DATA_DIR/.env" ]]; then
		cp "$ROOT/.env.dist" "$DATA_DIR/.env"
		echo "created $DATA_DIR/.env from .env.dist, review it"
	fi
}

run_app() {
	"$ENGINE" run "$@" \
		-v "$DATA_DIR/.env:$APP_DIR/.env:ro" \
		-v "$DATA_DIR/db:$APP_DIR/db" \
		"$IMAGE"
}

build() {
	local v
	v="$(version)"
	"$ENGINE" build -t "$IMAGE:$v" -t "$IMAGE:latest" "$ROOT"
	echo "built $IMAGE:$v"
}

exists() {
	"$ENGINE" container inspect "$NAME" >/dev/null 2>&1
}

start() {
	if exists; then
		echo "$NAME already exists, use restart" >&2
		exit 1
	fi
	prepare_data
	"$ENGINE" image inspect "$IMAGE" >/dev/null 2>&1 || build
	# creates missing tables, safe to run every time
	run_app --rm init
	local port
	port="$(http_port)"
	run_app -d --name "$NAME" --restart unless-stopped \
		-p "$PUBLISH_ADDR:$port:$port" prod >/dev/null
	echo "started $NAME on $PUBLISH_ADDR:$port (data: $DATA_DIR)"
}

stop() {
	if exists; then
		"$ENGINE" rm -f "$NAME" >/dev/null
		echo "stopped $NAME"
	else
		echo "not running"
	fi
}

case "${1:-}" in
build) build ;;
start) start ;;
stop) stop ;;
restart) stop; start ;;
logs) "$ENGINE" logs -f "$NAME" ;;
status) "$ENGINE" ps -a --filter "name=^$NAME\$" ;;
admin)
	# admin cli inside the running container, e.g. scripts/docker.sh admin party:list
	shift
	flags=(-i)
	[[ -t 0 ]] && flags+=(-t)
	"$ENGINE" exec "${flags[@]}" "$NAME" wichtelbot admin "$@"
	;;
save)
	# image tarball for servers without registry access: scripts/docker.sh load FILE
	mkdir -p "$ROOT/dist"
	out="$ROOT/dist/wichtelbot-image-$(version).tar.gz"
	"$ENGINE" save "$IMAGE:latest" | gzip >"$out"
	echo "saved: $out"
	;;
load)
	"$ENGINE" load -i "${2:?usage: $0 load FILE}"
	;;
*)
	echo "usage: $0 {build|start|stop|restart|logs|status|admin ...|save|load FILE}" >&2
	echo "  build    build the image from the current checkout" >&2
	echo "  start    init the database and run the container (builds if needed)" >&2
	echo "  stop     stop and remove the container (data stays in DATA_DIR)" >&2
	echo "  restart  stop + start, e.g. after build" >&2
	echo "  logs     follow container logs" >&2
	echo "  status   show the container" >&2
	echo "  admin    admin cli in the container, try: admin help" >&2
	echo "  save     export the image to dist/ for transfer" >&2
	echo "  load F   import an exported image" >&2
	exit 1
	;;
esac
