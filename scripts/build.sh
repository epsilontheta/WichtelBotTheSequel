#!/usr/bin/env bash
# Build a statically linked wichtelbot binary into dist/.
#
# The sqlite driver needs cgo, so a C compiler and a static libc are required
# (Arch: gcc + glibc, Debian: build-essential, Alpine: build-base).
#
# Usage: scripts/build.sh            run tests, then build
#        SKIP_TESTS=1 scripts/build.sh
#
# Env: GOOS / GOARCH as usual, OUT (default dist/wichtelbot)

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${OUT:-$ROOT/dist/wichtelbot}"

cd "$ROOT"

if [[ "${SKIP_TESTS:-0}" != "1" ]]; then
	echo "running tests ..."
	go vet ./...
	go test ./...
fi

echo "building $OUT ($(git describe --always --dirty 2>/dev/null || echo unknown)) ..."
mkdir -p "$(dirname "$OUT")"
CGO_ENABLED=1 go build \
	-trimpath \
	-tags 'osusergo netgo sqlite_omit_load_extension' \
	-ldflags '-s -w -linkmode external -extldflags "-static"' \
	-o "$OUT" .

echo "done: $OUT"
